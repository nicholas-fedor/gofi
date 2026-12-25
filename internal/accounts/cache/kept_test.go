// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// errKeptFetch is a fetch that fails.
var errKeptFetch = errors.New("server down")

// TestKept covers a kept lookup:
//   - the first Load fetches, and later Loads answer from what was kept.
//   - a failed fetch keeps nothing, and the next Load fetches again.
//   - the value expires after 10 minutes.
//   - Forget drops it.
func TestKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var kept Kept[[]string]

		fetches := 0
		fetch := func(context.Context) ([]string, error) {
			fetches++

			return []string{"Music"}, nil
		}

		failing := func(context.Context) ([]string, error) { return nil, errKeptFetch }

		_, err := kept.Load(t.Context(), failing)
		require.ErrorIs(t, err, errKeptFetch)

		value, err := kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, []string{"Music"}, value)

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 1, fetches, "the kept value answers")

		time.Sleep(DefaultTTL)

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 2, fetches, "an expired value is fetched again")

		kept.Forget()

		_, err = kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, 3, fetches, "a forgotten value is fetched again")
	})
}

// slowFetch returns a fetch that takes a second and counts its runs.
//
// Parameters:
//   - fetches: counts the runs.
//   - err: how each run fails, or nil.
//
// Returns:
//   - func(ctx context.Context) (int32, error): the fetch, which gives the number of its run or the
//     cause of its context.
func slowFetch(fetches *atomic.Int32, err error) func(ctx context.Context) (int32, error) {
	return func(ctx context.Context) (int32, error) {
		run := fetches.Add(1)

		select {
		case <-ctx.Done():
			return 0, context.Cause(ctx)
		case <-time.After(time.Second):
			return run, err
		}
	}
}

// TestKeptJoin covers a Load that comes while another one fetches. Both get the value or the
// failure of the one fetch, and a waiter whose own context ends leaves without either.
func TestKeptJoin(t *testing.T) {
	t.Parallel()

	for name, failure := range map[string]error{"value": nil, "failure": errKeptFetch} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var (
					kept    Kept[int32]
					fetches atomic.Int32
					wg      sync.WaitGroup
				)

				for range 3 {
					wg.Go(func() {
						_, err := kept.Load(t.Context(), slowFetch(&fetches, failure))
						assert.ErrorIs(t, err, failure)
					})
				}

				synctest.Wait()

				hurried, cancel := context.WithTimeout(t.Context(), time.Millisecond)
				defer cancel()

				_, err := kept.Load(hurried, slowFetch(&fetches, nil))
				require.ErrorIs(t, err, context.DeadlineExceeded)

				wg.Wait()
				assert.Equal(t, int32(1), fetches.Load())
			})
		})
	}
}

// TestKeptAbandoned covers a fetch whose caller gives up on it. The Load that waits for it fetches
// itself, and the value it keeps answers a Load whose context has already ended.
func TestKeptAbandoned(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
			wg      sync.WaitGroup
			waited  int32
			waitErr error
		)

		ctx, cancel := context.WithCancel(t.Context())

		wg.Go(func() {
			_, err := kept.Load(ctx, slowFetch(&fetches, nil))
			assert.ErrorIs(t, err, context.Canceled)
		})
		synctest.Wait()

		wg.Go(func() { waited, waitErr = kept.Load(t.Context(), slowFetch(&fetches, nil)) })
		synctest.Wait()

		cancel()
		wg.Wait()

		require.NoError(t, waitErr)
		assert.Equal(t, int32(2), waited)

		value, err := kept.Load(ctx, slowFetch(&fetches, nil))
		require.NoError(t, err)
		assert.Equal(t, int32(2), value)
	})
}

// TestKeptAnswered covers the calls that load a kept value, each through a connection of its own. The call
// that waits for a running fetch connects its service, as the call that fetches does. A later call from the
// kept value leaves the status as it is.
func TestKeptAnswered(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept Kept[[]string]
			wg   sync.WaitGroup
		)

		genres := func() source.Status {
			conn := source.Monitored(&source.Connection{Genres: func(ctx context.Context) ([]string, error) {
				return kept.Load(ctx, func(ctx context.Context) ([]string, error) {
					time.Sleep(time.Second)
					source.Answered(ctx)

					return []string{"Ambient"}, nil
				})
			}})

			_, err := conn.Genres(t.Context())
			if err != nil {
				t.Error(err)
			}

			return conn.ServiceStatus()
		}

		wg.Go(func() { assert.Equal(t, source.StatusConnected, genres(), "the call that fetches") })
		synctest.Wait()
		assert.Equal(t, source.StatusConnected, genres(), "the call that waits for the fetch")
		wg.Wait()

		assert.Equal(t, source.StatusUnchecked, genres(), "a call from memory")
	})
}

// TestKeptForgetDuringFetch covers Forget while a fetch runs for two Loads. Neither gets the value of that
// fetch. One of them fetches again and the other waits for it, and the value they get is kept.
func TestKeptForgetDuringFetch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
			wg      sync.WaitGroup
		)

		ctx := recording(t.Context())

		for range 2 {
			wg.Go(func() {
				value, err := kept.Load(ctx, slowFetch(&fetches, nil))
				if err != nil {
					t.Error(err)
				}

				assert.Equal(t, int32(2), value)
			})
		}

		synctest.Wait()
		kept.Forget()
		wg.Wait()

		conditions := recorded(ctx)
		require.Len(t, conditions, 2)
		assert.True(t, conditions[0]())
		assert.True(t, conditions[1]())

		value, err := kept.Load(t.Context(), slowFetch(&fetches, nil))
		require.NoError(t, err)
		assert.Equal(t, int32(2), value)
	})
}

// TestKeptForgetJoins covers a Load whose fetch outlasts a newer one that began after Forget. It gets the newer
// value without another fetch.
func TestKeptForgetJoins(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
			wg      sync.WaitGroup
		)

		wg.Go(func() {
			value, err := kept.Load(t.Context(), func(context.Context) (int32, error) {
				time.Sleep(time.Minute)

				return 0, nil
			})
			if err != nil {
				t.Error(err)
			}

			assert.Equal(t, int32(1), value)
		})
		synctest.Wait()

		kept.Forget()

		value, err := kept.Load(t.Context(), slowFetch(&fetches, nil))
		require.NoError(t, err)
		assert.Equal(t, int32(1), value)

		wg.Wait()
		assert.Equal(t, int32(1), kept.Last())
	})
}

// TestKeptStaleAfterWait covers a value that is kept and goes stale while a Load and a Renew wait for an
// older fetch, whose caller then gives up. The value is fetched again for both.
func TestKeptStaleAfterWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
			wg      sync.WaitGroup
		)

		ctx, cancel := context.WithCancel(t.Context())

		wg.Go(func() {
			_, err := kept.Load(ctx, func(ctx context.Context) (int32, error) {
				<-ctx.Done()

				return 0, context.Cause(ctx)
			})
			assert.ErrorIs(t, err, context.Canceled)
		})
		synctest.Wait()

		wg.Go(func() {
			value, err := kept.Load(t.Context(), slowFetch(&fetches, nil))
			if err != nil {
				t.Error(err)
			}

			assert.Equal(t, int32(2), value)
		})
		wg.Go(func() {
			value, err := kept.Renew(t.Context(), slowFetch(&fetches, nil))
			if err != nil {
				t.Error(err)
			}

			assert.Equal(t, int32(2), value)
		})
		synctest.Wait()

		kept.Forget()

		value, err := kept.Load(t.Context(), slowFetch(&fetches, nil))
		require.NoError(t, err)
		require.Equal(t, int32(1), value)

		time.Sleep(DefaultTTL)
		cancel()
		wg.Wait()
	})
}

// TestKeptLast covers the value kept last. It is the same while a new fetch runs, after one that failed, after
// one that Forget dropped, and once it is stale. The next value that is kept replaces it.
func TestKeptLast(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
		)

		// renewed fetches a value while last is kept.
		renewed := func(last int32, failure error) error {
			_, err := kept.Renew(t.Context(), func(ctx context.Context) (int32, error) {
				value, fetchErr := slowFetch(&fetches, failure)(ctx)
				assert.Equal(t, last, kept.Last())

				if value == 3 {
					kept.Forget()
				}

				return value, fetchErr
			})

			return err
		}

		require.NoError(t, renewed(0, nil))
		assert.Equal(t, int32(1), kept.Last())

		require.ErrorIs(t, renewed(1, errKeptFetch), errKeptFetch)
		assert.Equal(t, int32(1), kept.Last())

		require.NoError(t, renewed(1, nil))
		assert.Equal(t, int32(4), kept.Last(), "the value Forget dropped is fetched again")

		time.Sleep(DefaultTTL)
		assert.Equal(t, int32(4), kept.Last())
	})
}

// TestKeptRenew covers a value that is fetched again while it is fresh:
//   - a Load gets the kept value at once while the new fetch runs, and the new value after it.
//   - a fetch that fails leaves the kept value.
//   - a Renew that comes while a fetch runs waits for that fetch.
func TestKeptRenew(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[int32]
			fetches atomic.Int32
			wg      sync.WaitGroup
		)

		// loaded returns the value a Load gets.
		loaded := func() int32 {
			value, err := kept.Load(t.Context(), slowFetch(&fetches, nil))
			require.NoError(t, err)

			return value
		}

		require.Equal(t, int32(1), loaded())

		for range 2 {
			wg.Go(func() {
				value, err := kept.Renew(t.Context(), slowFetch(&fetches, nil))
				if err != nil {
					t.Error(err)
				}

				assert.Equal(t, int32(2), value)
			})
		}

		synctest.Wait()

		asked := time.Now()

		assert.Equal(t, int32(1), loaded())
		assert.Zero(t, time.Since(asked), "the kept value answers while the fetch runs")

		wg.Wait()
		assert.Equal(t, int32(2), loaded())

		_, err := kept.Renew(t.Context(), slowFetch(&fetches, errKeptFetch))
		require.ErrorIs(t, err, errKeptFetch)
		assert.Equal(t, int32(2), loaded())
	})
}

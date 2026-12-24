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

// TestKeptForgetDuringFetch covers Forget while a fetch runs. The next Load fetches again instead of
// waiting for it. The value of the older fetch arrives later and is not kept.
func TestKeptForgetDuringFetch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			kept    Kept[string]
			fetches atomic.Int32
			wg      sync.WaitGroup
			older   string
			oldErr  error
		)

		wg.Go(func() {
			older, oldErr = kept.Load(t.Context(), func(context.Context) (string, error) {
				time.Sleep(time.Minute)

				return "old", nil
			})
		})
		synctest.Wait()

		kept.Forget()

		fetch := func(context.Context) (string, error) {
			fetches.Add(1)

			return "new", nil
		}

		_, err := kept.Load(t.Context(), fetch)
		require.NoError(t, err)

		wg.Wait()

		require.NoError(t, oldErr)
		assert.Equal(t, "old", older)

		value, err := kept.Load(t.Context(), fetch)
		require.NoError(t, err)
		assert.Equal(t, "new", value)
		assert.Equal(t, int32(1), fetches.Load())
	})
}

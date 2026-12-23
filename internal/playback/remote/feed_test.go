// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// TestFollow covers a follow across restarts of gofi. It reports gofi offline at the start and
// once each time gofi quits, picks up gofi's state each time gofi starts, and ends with nil once
// canceled.
func TestFollow(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())

	var (
		states, outages atomic.Int32
		wg              sync.WaitGroup
		followErr       error
	)

	wg.Go(func() {
		followErr = Follow(ctx, data, 5*time.Millisecond,
			func(*Status) error {
				states.Add(1)

				return nil
			},
			func(error) error {
				outages.Add(1)

				return nil
			})
	})

	waitFor := func(count *atomic.Int32, want int32, what string) {
		require.Eventually(t, func() bool { return count.Load() >= want }, 5*time.Second, 5*time.Millisecond, what)
	}

	waitFor(&outages, 1, "offline before gofi starts")

	stop := serveState(t, data)
	waitFor(&states, 1, "the state once gofi starts")

	stop()
	waitFor(&outages, 2, "offline once gofi quits")

	heard := states.Load()

	serveState(t, data)
	waitFor(&states, heard+1, "the state once gofi starts again")

	cancel()
	wg.Wait()

	require.NoError(t, followErr, "a canceled follow ends cleanly")
	assert.Equal(t, int32(2), outages.Load(), "offline is reported once per outage")
}

// TestFollowFails covers a follow ending with the failure of its offline report while gofi is
// not running, and with the failure of its state report while gofi runs.
func TestFollowFails(t *testing.T) {
	t.Parallel()

	err := Follow(t.Context(), t.TempDir(), time.Millisecond,
		func(*Status) error { return nil }, func(error) error { return errRefused })
	require.ErrorIs(t, err, errRefused)

	data := t.TempDir()
	serveState(t, data)

	err = Follow(t.Context(), data, time.Millisecond,
		func(*Status) error { return errRefused }, func(error) error { return nil })
	require.ErrorIs(t, err, errRefused)
}

// TestFollowHangup covers a follow across a gofi that hangs up before its state is heard.
//
// A gofi that is stopping does so, during the hello or once the hello is answered. A gofi with too
// many connections says so first, or hangs up at once when many clients connect. Each time the follow
// reports the reason once and keeps trying. It reports a new reason once gofi quits, and then picks up
// the state of the next gofi.
func TestFollowHangup(t *testing.T) {
	t.Parallel()

	full := answerHello(func([]byte) string {
		return `{"error":{"message":"gofi has too many connections","code":3},"jsonrpc":"2.0","id":1}`
	})

	for _, tt := range []struct {
		// handle plays the gofi's side of a connection, which is the first one when nth is 0.
		handle func(conn net.Conn, nth int32)
		name   string
		want   []error
	}{
		{name: "during the hello", want: []error{ipc.ErrNotRunning}, handle: func(net.Conn, int32) {}},
		{
			name: "after the hello", want: []error{ipc.ErrNotRunning},
			handle: func(conn net.Conn, _ int32) { answerHello(acceptHello)(conn) },
		},
		{
			name: "too many connections", want: []error{ipc.ErrFull, ipc.ErrNotRunning},
			handle: func(conn net.Conn, nth int32) {
				if nth%2 == 0 {
					full(conn)
				}
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())

			var (
				states, hangups, outages atomic.Int32
				reasons                  []error
				wg                       sync.WaitGroup
			)

			stop := serveConns(t, data, func(conn net.Conn) {
				tt.handle(conn, hangups.Load())
				hangups.Add(1)
			})

			wg.Go(func() {
				err := Follow(ctx, data, 5*time.Millisecond,
					func(*Status) error {
						states.Add(1)

						return nil
					},
					func(reason error) error {
						reasons = append(reasons, reason)

						outages.Add(1)

						return nil
					})
				assert.NoError(t, err, "the follow runs until it is canceled")
			})

			require.Eventually(t, func() bool { return hangups.Load() >= 3 }, 5*time.Second, 5*time.Millisecond,
				"the follow tries again after each hang-up")

			stop()

			require.Eventually(t, func() bool { return int(outages.Load()) >= len(tt.want) },
				5*time.Second, 5*time.Millisecond, "the reason once gofi quit")

			serveState(t, data)

			require.Eventually(t, func() bool { return states.Load() >= 1 }, 5*time.Second, 5*time.Millisecond,
				"the state once gofi starts")

			cancel()
			wg.Wait()

			assert.Equal(t, tt.want, reasons, "each reason is reported once")
		})
	}
}

// TestFollowRefused covers a follow that ends with the failure of its hello.
//
// The hello may be refused, such as by a gofi of a newer protocol. Or a peer that speaks no gofi
// protocol may answer it.
func TestFollowRefused(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		reply   string
		refusal bool
	}{
		{
			name:    "refused",
			reply:   `{"error":{"message":"protocol 17 not supported, this gofi speaks 99","code":2},"jsonrpc":"2.0","id":1}`,
			refusal: true,
		},
		{name: "no gofi", reply: "SSH-2.0-OpenSSH_9.9", refusal: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			serveConns(t, data, answerHello(func([]byte) string { return tt.reply }))

			err := Follow(t.Context(), data, 5*time.Millisecond,
				func(*Status) error { return nil }, func(error) error { return errRefused })
			require.Error(t, err)
			require.NotErrorIs(t, err, errRefused, "the follow ends before it reports gofi offline")
			require.NotErrorIs(t, err, ipc.ErrClosed)

			_, refused := errors.AsType[*ipc.Error](err)
			assert.Equal(t, tt.refusal, refused, "the failure is the hello's refusal")
		})
	}
}

// TestFeed covers the state feed sending every change at once. It holds back changes of position
// alone to one a second, sends the last one held once its second is up, such as a seek while
// paused, and ends once the states end.
func TestFeed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctrl := mocks.NewMockController(t)
		states := make(chan playback.State)

		ctrl.EXPECT().Subscribe(mock.Anything).Return(states, nil).Once()

		playing := playback.State{Status: playback.StatusPlaying, Volume: 1}

		go func() {
			defer close(states)

			for _, step := range []struct {
				pos   time.Duration
				pause bool
				wait  time.Duration
			}{
				{0, false, 0},
				{200 * time.Millisecond, false, 200 * time.Millisecond}, // Held back.
				{900 * time.Millisecond, false, 700 * time.Millisecond}, // Held back and sent a second on.
				{1100 * time.Millisecond, true, 200 * time.Millisecond}, // Paused, which is sent at once.
				{5 * time.Second, true, 100 * time.Millisecond},         // A seek while paused, which is sent a second on.
			} {
				time.Sleep(step.wait)

				st := playing
				st.Position = step.pos

				if step.pause {
					st.Status = playback.StatusPaused
				}

				states <- st
			}

			time.Sleep(2 * positionInterval)
		}()

		var got []string

		err := Deps{Ctrl: ctrl, Paths: nil, Stations: nil, Links: nil}.feed(t.Context(), func(st *Status) error {
			got = append(got, st.Status+" "+clockOf(st.PositionMs))

			return nil
		})
		require.NoError(t, err, "the feed ends when the controller stops")
		assert.Equal(t, []string{"playing 0s", "playing 900ms", "paused 1.1s", "paused 5s"}, got)
	})
}

// TestFeedFails covers a feed that ends with the controller refusing the subscription, and one
// that ends with a send that fails.
func TestFeedFails(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockController(t)
	ctrl.EXPECT().Subscribe(mock.Anything).Return(nil, errRefused).Once()

	deps := Deps{Ctrl: ctrl, Paths: nil, Stations: nil, Links: nil}

	err := deps.feed(t.Context(), func(*Status) error { return nil })
	require.ErrorIs(t, err, errRefused)

	states := make(chan playback.State, 1)
	states <- playback.State{}

	ctrl.EXPECT().Subscribe(mock.Anything).Return(states, nil).Once()

	err = deps.feed(t.Context(), func(*Status) error { return errRefused })
	require.ErrorIs(t, err, errRefused)
}

// TestSamePosition covers which changes to a state with the same queue count as a change of
// position alone.
func TestSamePosition(t *testing.T) {
	t.Parallel()

	base := Status{Status: "playing", Repeat: "off", QueueVersion: 1, QueueLength: 1, Current: 1, Volume: 1}

	moved := base
	moved.PositionMs, moved.Version = 5000, 9
	assert.True(t, samePosition(&base, &moved))

	for name, change := range map[string]func(*Status){
		"status":  func(st *Status) { st.Status = "paused" },
		"volume":  func(st *Status) { st.Volume = 0.5 },
		"current": func(st *Status) { st.Current = 2 },
		"queue":   func(st *Status) { st.QueueVersion = 2 },
		"title":   func(st *Status) { st.StreamTitle = "Teardrop" },
		"art":     func(st *Status) { st.StreamArt = "https://x.example/mezzanine.jpg" },
		"error":   func(st *Status) { st.Error = "boom" },
		"loading": func(st *Status) { st.Loading = true },
	} {
		other := base
		change(&other)
		assert.False(t, samePosition(&base, &other), name)
	}
}

// TestStateFilter covers the states a stream sends.
//
// It sends the first state, and a change of position alone once a second has passed. It sends any
// other change and a new queue version at once. A change held back waits out the second since the
// last state sent, and is sent once.
func TestStateFilter(t *testing.T) {
	t.Parallel()

	var filter stateFilter

	start := time.Now()
	st := playback.State{
		Queue:        []queue.Entry{{ID: 1, Item: queue.Item{Title: "One"}}},
		QueueVersion: 1, Current: 1, Volume: 1, Status: playback.StatusPlaying,
	}

	first, send := filter.next(&st, start)
	require.True(t, send)
	assert.Equal(t, &Entry{Title: "One", ID: 1}, first.Entry)

	st.Position = 250 * time.Millisecond
	_, send = filter.next(&st, start.Add(250*time.Millisecond))
	assert.False(t, send, "a change of position alone waits")

	wait, holding := filter.wait(start.Add(250 * time.Millisecond))
	require.True(t, holding)
	assert.Equal(t, 750*time.Millisecond, wait, "it waits out the second since the last state sent")

	st.Position = time.Second
	_, send = filter.next(&st, start.Add(positionInterval))
	assert.True(t, send, "a change of position alone is sent once the interval passed")

	_, holding = filter.wait(start.Add(positionInterval))
	assert.False(t, holding, "a state sent leaves none held back")

	st.Volume = 0.5
	_, send = filter.next(&st, start.Add(positionInterval))
	assert.True(t, send, "another change is sent at once")

	st.Queue = append(slices.Clone(st.Queue), queue.Entry{ID: 2, Item: queue.Item{Title: "Two"}})
	st.QueueVersion = 2
	added, send := filter.next(&st, start.Add(positionInterval))
	require.True(t, send, "a new queue is sent at once")
	assert.Equal(t, 2, added.QueueLength)

	st.Position = 1500 * time.Millisecond
	_, send = filter.next(&st, start.Add(1500*time.Millisecond))
	require.False(t, send)

	wait, holding = filter.wait(start.Add(3 * positionInterval))
	require.True(t, holding)
	assert.Zero(t, wait, "a change held past its second is due at once")

	held := filter.release(start.Add(3 * positionInterval))
	assert.Equal(t, int64(1500), held.PositionMs)

	_, holding = filter.wait(start.Add(3 * positionInterval))
	assert.False(t, holding, "a released change is sent")
}

// clockOf formats milliseconds for test output.
//
// Parameters:
//   - ms: the time in milliseconds.
//
// Returns:
//   - string: the time, such as "1.1s".
func clockOf(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).String()
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// errStop ends a Follow from its callback.
var errStop = errors.New("stop following")

// TestFollow covers a stream delivering every change at once, holding back changes of position
// alone to one a second, and ending when the instance hangs up.
func TestFollow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctrl := mocks.NewMockController(t)
		states := make(chan playback.State)

		ctrl.EXPECT().Subscribe(mock.Anything).Return(states, nil).Once()

		client, err := greet(t.Context(), serveOnPipe(t, ctrl, mocks.NewMockResolver(t), mocks.NewMockConfigurer(t)))
		require.NoError(t, err)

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
				{time.Second, false, 800 * time.Millisecond},            // A second on: sent.
				{1100 * time.Millisecond, true, 100 * time.Millisecond}, // Paused: sent at once.
			} {
				time.Sleep(step.wait)

				st := playing
				st.Position = step.pos

				if step.pause {
					st.Status = playback.StatusPaused
				}

				states <- st
			}
		}()

		var got []string

		err = client.Follow(t.Context(), func(st *Status) error {
			got = append(got, st.Status+" "+clockOf(st.PositionMs))

			return nil
		})
		require.ErrorIs(t, err, ErrClosed, "the stream ends when the controller stops")
		assert.Equal(t, []string{"playing 0s", "playing 1s", "paused 1.1s"}, got)
	})
}

// TestFollowEnds covers Follow returning the callback's failure, and nothing when its context is
// canceled.
func TestFollowEnds(t *testing.T) {
	t.Parallel()

	for _, cancelIt := range []bool{false, true} {
		ctrl := mocks.NewMockController(t)
		states := make(chan playback.State, 1)
		states <- playback.State{}

		ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(
			func(ctx context.Context) (<-chan playback.State, error) {
				context.AfterFunc(ctx, func() { close(states) })

				return states, nil
			},
		).Once()

		client, err := greet(t.Context(), serveOnPipe(t, ctrl, mocks.NewMockResolver(t), mocks.NewMockConfigurer(t)))
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())

		err = client.Follow(ctx, func(*Status) error {
			if cancelIt {
				cancel()

				return nil
			}

			return errStop
		})

		cancel()

		if cancelIt {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, errStop)
		}
	}
}

// TestFollowSubscribeFails covers a stream that ends at once because the controller refuses the
// subscription.
func TestFollowSubscribeFails(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockController(t)
	ctrl.EXPECT().Subscribe(mock.Anything).Return(nil, errRefused).Once()

	client, err := greet(t.Context(), serveOnPipe(t, ctrl, mocks.NewMockResolver(t), mocks.NewMockConfigurer(t)))
	require.NoError(t, err)

	err = client.Follow(t.Context(), func(*Status) error { return nil })
	require.ErrorIs(t, err, ErrClosed)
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
		"error":   func(st *Status) { st.Error = "boom" },
		"loading": func(st *Status) { st.Loading = true },
	} {
		other := base
		change(&other)
		assert.False(t, samePosition(&base, &other), name)
	}
}

// TestStateFilter covers the states a stream sends: the first, a change of position alone once
// positionInterval passed, any other change at once, and a new queue version at once.
func TestStateFilter(t *testing.T) {
	t.Parallel()

	var filter stateFilter

	start := time.Now()
	st := playback.State{
		Queue:        []playback.Entry{{ID: 1, Item: playback.Item{Title: "One"}}},
		QueueVersion: 1, Current: 1, Volume: 1, Status: playback.StatusPlaying,
	}

	first, send := filter.next(&st, start)
	require.True(t, send)
	assert.Equal(t, &Entry{Title: "One", ID: 1}, first.Entry)

	st.Position = 250 * time.Millisecond
	_, send = filter.next(&st, start.Add(250*time.Millisecond))
	assert.False(t, send, "a change of position alone waits")

	st.Position = time.Second
	_, send = filter.next(&st, start.Add(positionInterval))
	assert.True(t, send, "a change of position alone is sent once the interval passed")

	st.Volume = 0.5
	_, send = filter.next(&st, start.Add(positionInterval))
	assert.True(t, send, "another change is sent at once")

	st.Queue = append(slices.Clone(st.Queue), playback.Entry{ID: 2, Item: playback.Item{Title: "Two"}})
	st.QueueVersion = 2
	added, send := filter.next(&st, start.Add(positionInterval))
	require.True(t, send, "a new queue is sent at once")
	assert.Equal(t, 2, added.QueueLength)
}

// clockOf formats milliseconds for test output.
//
// Parameters:
//   - ms: the time in milliseconds.
//
// Returns:
//   - string: the time, such as 1.1s.
func clockOf(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).String()
}

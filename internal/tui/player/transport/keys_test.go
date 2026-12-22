// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"context"
	"math"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport/mocks"
)

// runCall returns a call whose command runs the controller call at once and requires it to
// succeed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - ask.Call: the call.
func runCall(t *testing.T) ask.Call {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			require.NoError(t, fn(t.Context()))

			return nil
		}
	}
}

// press runs the command of a transport key, which must be one.
//
// Parameters:
//   - t: the test.
//   - keys: the transport keys.
//   - key: the key's name.
//   - st: the playback state.
func press(t *testing.T, keys *Keys, key string, st *playback.State) {
	t.Helper()

	cmd, ok := keys.Key(key, st)
	require.True(t, ok, "%s is a transport key", key)
	require.NotNil(t, cmd)
	cmd()
}

// TestKey covers what each transport key calls on the controller:
//   - space, n, and p play and pause, skip ahead, and skip back.
//   - s turns shuffle the other way, and r steps to the next repeat mode.
//   - the arrow keys seek 5 s, and shift+arrow 30 s, never before the start.
//   - +, =, and - turn the volume 5% up and down.
//   - a key that is no transport key is left to the caller.
func TestKey(t *testing.T) {
	t.Parallel()

	st := playback.State{Position: 20 * time.Second, Volume: 0.5, Shuffle: true, Repeat: queue.RepeatAll}
	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	ctrl.EXPECT().Toggle(t.Context()).Return(nil).Once()
	ctrl.EXPECT().Next(t.Context()).Return(nil).Once()
	ctrl.EXPECT().Prev(t.Context()).Return(nil).Once()
	ctrl.EXPECT().SetShuffle(t.Context(), false).Return(nil).Once()
	ctrl.EXPECT().SetRepeat(t.Context(), queue.RepeatOne).Return(nil).Once()

	for _, key := range []string{keymap.Space, keymap.Next, keymap.Prev, keymap.Shuffle, keymap.Repeat} {
		press(t, keys, key, &st)
	}

	for key, want := range map[string]time.Duration{
		keymap.Left: 15 * time.Second, keymap.Right: 25 * time.Second, keymap.JumpBack: 0,
		keymap.JumpForward: 50 * time.Second,
	} {
		ctrl.EXPECT().Seek(t.Context(), want).Return(nil).Once()
		press(t, keys, key, &st)
	}

	for key, want := range map[string]float64{keymap.VolumeUp: 0.55, keymap.VolumeUpPlain: 0.55, keymap.VolumeDown: 0.45} {
		ctrl.EXPECT().SetVolume(t.Context(), want).Return(nil).Once()
		press(t, keys, key, &st)
	}

	cmd, ok := keys.Key(keymap.Enter, &st)
	assert.False(t, ok, "enter is no transport key")
	assert.Nil(t, cmd)
}

// TestShuffleKeyReadsThePress covers the s key turning shuffle the other way from what the state
// had when the key was pressed.
//
// A snapshot that arrives between the press and the command running changes nothing the command
// sets.
func TestShuffleKeyReadsThePress(t *testing.T) {
	t.Parallel()

	st := playback.State{Shuffle: true}
	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	cmd, ok := keys.Key(keymap.Shuffle, &st)
	require.True(t, ok)
	require.NotNil(t, cmd)

	st.Shuffle = false

	ctrl.EXPECT().SetShuffle(t.Context(), false).Return(nil).Once()
	cmd()
}

// TestMute covers m asking the controller to mute an output that plays, and to unmute a muted one.
// A volume key steps from the level the mute kept.
func TestMute(t *testing.T) {
	t.Parallel()

	st := playback.State{Volume: 0.6}
	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	ctrl.EXPECT().SetMuted(t.Context(), true).Return(nil).Once()
	press(t, keys, keymap.Mute, &st)

	st.Muted = true

	ctrl.EXPECT().SetMuted(t.Context(), false).Return(nil).Once()
	keys.Mute(&st)()

	ctrl.EXPECT().SetVolume(t.Context(), 0.65).Return(nil).Once()
	press(t, keys, keymap.VolumeUp, &st)
}

// TestWheel covers a step of the wheel turning the volume by 1%, up for a step up and down for a
// step down.
func TestWheel(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]float64{keymap.Up: 0.51, keymap.Down: 0.49} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			st := playback.State{Volume: 0.5}
			ctrl := mocks.NewMockControls(t)
			keys := NewKeys(ctrl, runCall(t))

			ctrl.EXPECT().SetVolume(t.Context(), mock.MatchedBy(func(v float64) bool {
				return math.Abs(v-want) < 1e-9
			})).Return(nil).Once()
			keys.Wheel(key, &st)()
		})
	}
}

// TestWheelNotch covers the steps a terminal such as Ghostty reports for one notch at once turning
// the volume once, and the next notch turning it again.
func TestWheelNotch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st := playback.State{Volume: 0.5}
		ctrl := mocks.NewMockControls(t)
		keys := NewKeys(ctrl, runCall(t))

		ctrl.EXPECT().SetVolume(mock.Anything, mock.Anything).Return(nil).Twice()

		cmd := keys.Wheel(keymap.Up, &st)
		require.NotNil(t, cmd, "the first step of the notch")
		cmd()
		assert.Nil(t, keys.Wheel(keymap.Up, &st), "the second step of the notch")
		assert.Nil(t, keys.Wheel(keymap.Up, &st), "the third step of the notch")

		time.Sleep(notchBurst)

		cmd = keys.Wheel(keymap.Up, &st)
		require.NotNil(t, cmd, "the next notch")
		cmd()
	})
}

// TestAsked covers the asks of the menu of what plays that no key does. Stop asks the controller to
// stop, and a choice of the sleep timer sets it. Any other message is no such ask.
func TestAsked(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))
	timer := sleep.Timer{At: time.Time{}, TrackEnd: true}

	ctrl.EXPECT().Stop(t.Context()).Return(nil).Once()
	ctrl.EXPECT().SetSleep(t.Context(), timer).Return(nil).Once()

	cmd, ok := keys.Asked(ask.StopMsg{})
	require.True(t, ok)
	cmd()

	cmd, ok = keys.Asked(ask.SleepMsg{Wait: 0, TrackEnd: true})
	require.True(t, ok)
	cmd()

	_, ok = keys.Asked(ask.CopyMsg{Text: "x"})
	assert.False(t, ok)
}

// TestSeek covers a seek to a position.
func TestSeek(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	ctrl.EXPECT().Seek(t.Context(), 95*time.Second).Return(nil).Once()

	cmd := keys.Seek(95 * time.Second)
	require.NotNil(t, cmd)
	cmd()
}

// TestWheelSeek covers a notch of the wheel over the progress bar seeking 5 seconds on for a step
// up and back for a step down, and the other steps of its notch seeking nothing.
func TestWheelSeek(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]time.Duration{keymap.Up: 65 * time.Second, keymap.Down: 55 * time.Second} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				st := playback.State{Position: time.Minute, Duration: 5 * time.Minute}
				ctrl := mocks.NewMockControls(t)
				keys := NewKeys(ctrl, runCall(t))

				ctrl.EXPECT().Seek(mock.Anything, want).Return(nil).Once()

				cmd := keys.WheelSeek(key, &st)
				require.NotNil(t, cmd)
				cmd()
				assert.Nil(t, keys.WheelSeek(key, &st), "another step of the same notch")
			})
		})
	}
}

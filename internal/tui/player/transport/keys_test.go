// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport/mocks"
)

// runCall returns a call whose command runs the controller call at once and requires it to
// succeed.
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
func press(t *testing.T, keys *Keys, key string, st *playback.State) {
	t.Helper()

	cmd, ok := keys.Key(key, st)
	require.True(t, ok, "%s is a transport key", key)
	require.NotNil(t, cmd)
	cmd()
}

// TestKey covers each transport key reaching the controller:
//   - space, n and p play and pause, skip ahead and skip back.
//   - s turns shuffle the other way, and r steps to the next repeat mode.
//   - the arrow keys seek 5 s, and shift+arrow 30 s, never before the start.
//   - +, = and - turn the volume 5% up and down.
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

// TestShuffleKeyReadsThePress covers the s key asking for the shuffle the state held when it was
// pressed.
//
// A snapshot that lands between the press and the command running changes nothing it asks.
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

// TestMute covers m silencing the output and the next m restoring the volume from before.
//
// A volume key in between ends the mute, so m silences again. Nothing is kept while the volume is
// already zero.
func TestMute(t *testing.T) {
	t.Parallel()

	st := playback.State{Volume: 0.6}
	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	ctrl.EXPECT().SetVolume(t.Context(), 0.0).Return(nil).Times(3)
	ctrl.EXPECT().SetVolume(t.Context(), 0.6).Return(nil).Once()

	press(t, keys, keymap.Mute, &st)
	assert.InDelta(t, 0.6, keys.unmuted, 0, "the volume to restore")

	st.Volume = 0
	keys.Mute(&st)()
	assert.Zero(t, keys.unmuted, "the mute ended")

	keys.Mute(&st)()
	assert.Zero(t, keys.unmuted, "nothing to restore from zero")

	st.Volume = 0.6
	keys.unmuted = 0.6

	ctrl.EXPECT().SetVolume(t.Context(), 0.65).Return(nil).Once()
	keys.Volume(keymap.VolumeUp, &st)()
	assert.Zero(t, keys.unmuted, "a volume key ends the mute")

	keys.Mute(&st)()
	assert.InDelta(t, 0.6, keys.unmuted, 0)
}

// TestSeek covers a seek to a position, as a drag of the progress bar ends.
func TestSeek(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	keys := NewKeys(ctrl, runCall(t))

	ctrl.EXPECT().Seek(t.Context(), 95*time.Second).Return(nil).Once()

	cmd := keys.Seek(95 * time.Second)
	require.NotNil(t, cmd)
	cmd()
}

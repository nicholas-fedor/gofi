// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Controls is the part of the playback controller the transport keys drive.
type Controls interface {
	// Toggle pauses what plays, or plays what is paused.
	Toggle(ctx context.Context) error
	// Next plays the next entry.
	Next(ctx context.Context) error
	// Prev plays the previous entry, or the current one from its start.
	Prev(ctx context.Context) error
	// Seek moves the current entry to pos.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the volume, from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// Keys is the transport keys of every player, and the volume a mute keeps to restore.
//
// They drive playback as the controls of the button row do when clicked.
type Keys struct {
	// ctrl receives the playback commands.
	ctrl Controls
	// call turns a controller call into a command that reports its failure.
	call ask.Call
	// unmuted is the volume to restore when mute ends, or zero when not muted.
	unmuted float64
}

// Seek and volume steps of the transport keys.
const (
	// SeekStep is the seek distance of an arrow key.
	SeekStep = 5 * time.Second
	// seekJump is the seek distance of a shift+arrow key.
	seekJump = 30 * time.Second
	// volumeStep is how much one volume key press changes the volume.
	volumeStep = 0.05
)

// NewKeys returns the transport keys, not muted.
//
// Parameters:
//   - ctrl: the controller the keys drive.
//   - call: turns a controller call into a command that reports its failure.
//
// Returns:
//   - *Keys: the keys.
func NewKeys(ctrl Controls, call ask.Call) *Keys {
	return &Keys{ctrl: ctrl, call: call, unmuted: 0}
}

// Key handles the transport keys: play/pause, next, previous, shuffle, repeat, the seek keys,
// the volume keys and mute.
//
// Parameters:
//   - key: the key press.
//   - st: the playback state the keys act on.
//
// Returns:
//   - tea.Cmd: the command the key starts.
//   - bool: whether the key is a transport key.
func (k *Keys) Key(key string, st *playback.State) (tea.Cmd, bool) {
	switch key {
	case keymap.Space:
		return k.call(k.ctrl.Toggle), true
	case keymap.Next:
		return k.call(k.ctrl.Next), true
	case keymap.Prev:
		return k.call(k.ctrl.Prev), true
	case keymap.Shuffle:
		// The shuffle is read now, on the update loop, since the command runs on another
		// goroutine while snapshots keep replacing the state.
		on := !st.Shuffle

		return k.call(func(ctx context.Context) error { return k.ctrl.SetShuffle(ctx, on) }), true
	case keymap.Repeat:
		next := playback.NextRepeat(st.Repeat)

		return k.call(func(ctx context.Context) error { return k.ctrl.SetRepeat(ctx, next) }), true
	case keymap.Left, keymap.Right, keymap.JumpBack, keymap.JumpForward:
		step := map[string]time.Duration{
			keymap.Left: -SeekStep, keymap.Right: SeekStep, keymap.JumpBack: -seekJump, keymap.JumpForward: seekJump,
		}[key]

		return k.Seek(playback.SeekTarget(st.Position, step)), true
	case keymap.VolumeUp, keymap.VolumeUpPlain, keymap.VolumeDown:
		return k.Volume(key, st), true
	case keymap.Mute:
		return k.Mute(st), true
	default:
		return nil, false
	}
}

// Mute silences output, or restores the volume from before the mute.
//
// Parameters:
//   - st: the playback state, for the volume.
//
// Returns:
//   - tea.Cmd: the volume command.
func (k *Keys) Mute(st *playback.State) tea.Cmd {
	target := 0.0

	if k.unmuted > 0 {
		target, k.unmuted = k.unmuted, 0
	} else if st.Volume > 0 {
		k.unmuted = st.Volume
	}

	return k.call(func(ctx context.Context) error { return k.ctrl.SetVolume(ctx, target) })
}

// Seek moves the current entry to a position, as the seek keys and a drag of the progress bar
// do.
//
// Parameters:
//   - target: the position.
//
// Returns:
//   - tea.Cmd: the seek command.
func (k *Keys) Seek(target time.Duration) tea.Cmd {
	return k.call(func(ctx context.Context) error { return k.ctrl.Seek(ctx, target) })
}

// Volume changes the volume for a volume key, and ends mute.
//
// The volume down key turns it down, and any other key turns it up.
//
// Parameters:
//   - key: the volume key press.
//   - st: the playback state, for the volume.
//
// Returns:
//   - tea.Cmd: the volume command.
func (k *Keys) Volume(key string, st *playback.State) tea.Cmd {
	step := volumeStep
	if key == keymap.VolumeDown {
		step = -volumeStep
	}

	target := playback.VolumeTarget(st.Volume, step)

	k.unmuted = 0

	return k.call(func(ctx context.Context) error { return k.ctrl.SetVolume(ctx, target) })
}

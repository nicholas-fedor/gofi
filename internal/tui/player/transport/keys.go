// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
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
	// SetVolume sets the volume, from 0 to 1, and ends a mute.
	SetVolume(ctx context.Context, volume float64) error
	// SetMuted mutes the output, or brings it back to the volume.
	SetMuted(ctx context.Context, muted bool) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
	// Stop stops output and releases the current track. It leaves the queue as it is.
	Stop(ctx context.Context) error
	// SetSleep sets the sleep timer, or turns it off with the zero timer.
	SetSleep(ctx context.Context, timer sleep.Timer) error
}

// Keys is the transport keys of every player.
//
// They drive playback as the controls of the button row do when clicked.
type Keys struct {
	// wheeled is when a step of the wheel last turned the volume.
	wheeled time.Time
	// ctrl receives the playback commands.
	ctrl Controls
	// call turns a controller call into a command that reports its failure.
	call ask.Call
}

// Seek and volume steps of the transport keys.
const (
	// SeekStep is the seek distance of an arrow key.
	SeekStep = 5 * time.Second
	// SeekJump is the seek distance of a shift+arrow key.
	SeekJump = 30 * time.Second
	// volumeStep is how much one press of a volume key changes the volume.
	volumeStep = 0.05
	// notchBurst is how long after a step of the wheel turns the volume the wheel's further steps
	// belong to the same notch. A terminal such as Ghostty reports one notch as several steps at
	// once, and fast turning still leaves notches further apart than this.
	notchBurst = 15 * time.Millisecond
)

// NewKeys returns the transport keys.
//
// Parameters:
//   - ctrl: the controller the keys drive.
//   - call: turns a controller call into a command that reports its failure.
//
// Returns:
//   - *Keys: the keys.
func NewKeys(ctrl Controls, call ask.Call) *Keys {
	return &Keys{wheeled: time.Time{}, ctrl: ctrl, call: call}
}

// Asked takes the asks of the menu of what plays that no key does:
//   - a stop, which leaves the queue as it is, with the current entry at its start.
//   - a sleep timer to set, a wait counting from now.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the ask starts, or nil.
//   - bool: whether the message was such an ask.
func (k *Keys) Asked(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.StopMsg:
		return k.call(k.ctrl.Stop), true
	case ask.SleepMsg:
		timer := msg.Timer(time.Now())

		return k.call(func(ctx context.Context) error { return k.ctrl.SetSleep(ctx, timer) }), true
	default:
		return nil, false
	}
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
			keymap.Left: -SeekStep, keymap.Right: SeekStep, keymap.JumpBack: -SeekJump, keymap.JumpForward: SeekJump,
		}[key]

		return k.Seek(playback.SeekTarget(st.Position, step)), true
	case keymap.VolumeUp, keymap.VolumeUpPlain, keymap.VolumeDown:
		step := map[string]float64{
			keymap.VolumeUp: volumeStep, keymap.VolumeUpPlain: volumeStep, keymap.VolumeDown: -volumeStep,
		}[key]

		return k.volume(step, st), true
	case keymap.Mute:
		return k.Mute(st), true
	default:
		return nil, false
	}
}

// Mute turns the output's sound off, or brings it back to the volume the mute kept.
//
// Parameters:
//   - st: the playback state, for whether the output is muted.
//
// Returns:
//   - tea.Cmd: the mute command.
func (k *Keys) Mute(st *playback.State) tea.Cmd {
	muted := !st.Muted

	return k.call(func(ctx context.Context) error { return k.ctrl.SetMuted(ctx, muted) })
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

// Wheel changes the volume by [playback.WheelStep] for a notch of the wheel over it, and ends
// mute.
//
// A step down turns it down, and any other step turns it up. Steps within 15 ms of the one that
// turned the volume belong to its notch, and turn nothing.
//
// Parameters:
//   - key: keymap.Down for a step down, or keymap.Up for a step up.
//   - st: the playback state, for the volume.
//
// Returns:
//   - tea.Cmd: the volume command, or nil for a step of the same notch.
func (k *Keys) Wheel(key string, st *playback.State) tea.Cmd {
	if !k.notch() {
		return nil
	}

	if key == keymap.Down {
		return k.volume(-playback.WheelStep, st)
	}

	return k.volume(playback.WheelStep, st)
}

// WheelSeek seeks 5 seconds for a notch of the wheel over the progress bar, as the arrow keys do:
// back for a step down, and on for any other step. Steps within 15 ms of the one that sought
// belong to its notch, and seek nothing.
//
// Parameters:
//   - key: keymap.Down for a step down, or keymap.Up for a step up.
//   - st: the playback state, for the position.
//
// Returns:
//   - tea.Cmd: the seek, or nil for a step of the same notch.
func (k *Keys) WheelSeek(key string, st *playback.State) tea.Cmd {
	if !k.notch() {
		return nil
	}

	step := SeekStep
	if key == keymap.Down {
		step = -SeekStep
	}

	return k.Seek(playback.SeekTarget(st.Position, step))
}

// notch reports whether a step of the wheel starts a notch of its own, as a step more than 15 ms
// after the last notch does. It counts the step as the notch's start when it does.
//
// Returns:
//   - bool: whether the step starts a notch.
func (k *Keys) notch() bool {
	now := time.Now()
	if now.Sub(k.wheeled) < notchBurst {
		return false
	}

	k.wheeled = now

	return true
}

// volume changes the volume by step, and ends mute.
//
// Parameters:
//   - step: how much to change the volume, negative to turn it down.
//   - st: the playback state, for the volume.
//
// Returns:
//   - tea.Cmd: the volume command.
func (k *Keys) volume(step float64, st *playback.State) tea.Cmd {
	target := playback.VolumeTarget(st.Volume, step)

	return k.call(func(ctx context.Context) error { return k.ctrl.SetVolume(ctx, target) })
}

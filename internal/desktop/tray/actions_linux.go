// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"
	"slices"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// run does what a menu item or a click asks, logging a failure.
//
// Parameters:
//   - act: what to do.
func (t *tray) run(act action) {
	ctx, cancel := context.WithTimeout(t.ctx, commandTimeout)
	defer cancel()

	var err error

	switch act {
	case actOpen:
		err = t.app.Raise(ctx)
	case actQuit:
		t.app.Quit()
	case actToggle, actPrev, actNext, actShuffle, actRepeatOff, actRepeatAll, actRepeatOne:
		err = t.command(ctx, act)
	case actNone:
	default:
	}

	if err != nil {
		t.log.Warn().Err(err).Int("action", int(act)).Msg("tray icon command failed")
	}
}

// command sends the controller the playback command of an action.
//
// Parameters:
//   - ctx: bounds the command.
//   - act: a playback action.
//
// Returns:
//   - error: the controller's failure.
func (t *tray) command(ctx context.Context, act action) error {
	switch act {
	case actToggle:
		return t.ctrl.Toggle(ctx) //nolint:wrapcheck // run logs it as is.
	case actPrev:
		return t.ctrl.Prev(ctx) //nolint:wrapcheck // run logs it as is.
	case actNext:
		return t.ctrl.Next(ctx) //nolint:wrapcheck // run logs it as is.
	case actShuffle:
		return t.ctrl.SetShuffle(ctx, !t.checked(idShuffle)) //nolint:wrapcheck // run logs it as is.
	case actNone, actRepeatOff, actRepeatAll, actRepeatOne, actOpen, actQuit:
		return t.ctrl.SetRepeat(ctx, repeatOf(act)) //nolint:wrapcheck // run logs it as is.
	default:
		return nil
	}
}

// scroll changes the volume by [playback.WheelStep] for each notch the wheel turned, up for louder.
//
// Parameters:
//   - delta: how far the wheel turned. A notch is 120 units, and part of one counts as one.
func (t *tray) scroll(delta int32) {
	notches := delta / wheelStep

	switch {
	case notches == 0 && delta > 0:
		notches = 1
	case notches == 0:
		notches = -1
	default:
	}

	t.mu.Lock()

	volume := playback.VolumeTarget(t.volume, float64(notches)*playback.WheelStep)

	t.volume = volume
	t.mu.Unlock()

	ctx, cancel := context.WithTimeout(t.ctx, commandTimeout)
	defer cancel()

	err := t.ctrl.SetVolume(ctx, volume)
	if err != nil {
		t.log.Warn().Err(err).Msg("tray icon could not change the volume")
	}
}

// checked reports whether a check item of the menu is on.
//
// Parameters:
//   - id: the item.
//
// Returns:
//   - bool: whether it is on.
func (t *tray) checked(id int32) bool {
	found, ok := t.find(id)

	return ok && found.checked
}

// repeatOf returns the repeat mode a repeat item chooses.
//
// Parameters:
//   - act: the item's action.
//
// Returns:
//   - queue.Repeat: the mode.
func repeatOf(act action) queue.Repeat {
	switch act {
	case actRepeatAll:
		return queue.RepeatAll
	case actRepeatOne:
		return queue.RepeatOne
	case actNone, actToggle, actPrev, actNext, actShuffle, actRepeatOff, actOpen, actQuit:
		return queue.RepeatOff
	default:
		return queue.RepeatOff
	}
}

// appeared reports whether a NameOwnerChanged signal tells of the tray gaining an owner, such as
// when the desktop's panel starts again.
//
// Parameters:
//   - signal: the signal.
//
// Returns:
//   - bool: whether the tray has a new owner.
func appeared(signal *dbus.Signal) bool {
	const ownerFields = 3

	if signal == nil || signal.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(signal.Body) != ownerFields {
		return false
	}

	owner, ok := signal.Body[2].(string)

	return ok && owner != ""
}

// sameItem reports whether two menu items show the same, submenus included.
//
// Parameters:
//   - a: an item.
//   - b: another.
//
// Returns:
//   - bool: whether they are the same.
func sameItem(a, b menuItem) bool {
	return a.label == b.label && a.id == b.id && a.act == b.act && a.toggle == b.toggle && a.enabled == b.enabled &&
		a.checked == b.checked && a.separator == b.separator && slices.EqualFunc(a.children, b.children, sameItem)
}

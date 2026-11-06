// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"context"
	"math"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// methods are the object's methods, which the widget's controls call.
type methods struct {
	// w is the object.
	w *widget
}

// Errors the methods return over the bus.
const (
	// errNotSupported is the error of a method gofi cannot carry out as it runs.
	errNotSupported = "org.freedesktop.DBus.Error.NotSupported"
	// errInvalidArgs is the error of a method called with a value it does not take.
	errInvalidArgs = "org.freedesktop.DBus.Error.InvalidArgs"
	// maxPositionMs is the longest position SetPosition takes, in milliseconds.
	maxPositionMs = float64(math.MaxInt64 / int64(time.Millisecond))
)

// Next plays the following entry.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) Next() *dbus.Error {
	return m.run("Next", m.w.ctrl.Next)
}

// Open opens the TUI of gofi serve in a terminal.
//
// Returns:
//   - *dbus.Error: NotSupported for a gofi that runs its own TUI, or the failure to open it.
func (m methods) Open() *dbus.Error {
	if m.w.app == nil {
		return notServing()
	}

	return m.run("Open", m.w.app.Raise)
}

// Previous restarts the current entry or plays the preceding one.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) Previous() *dbus.Error {
	return m.run("Previous", m.w.ctrl.Prev)
}

// Quit stops gofi serve.
//
// Returns:
//   - *dbus.Error: NotSupported for a gofi that runs its own TUI.
func (m methods) Quit() *dbus.Error {
	if m.w.app == nil {
		return notServing()
	}

	m.w.app.Quit()

	return nil
}

// SetPosition moves the current entry to a position. It takes a double, as the widget's QML
// sends a number.
//
// Parameters:
//   - positionMs: the position in milliseconds. A negative one or NaN counts as 0, and one past
//     the longest duration counts as that duration.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) SetPosition(positionMs float64) *dbus.Error {
	return m.run("SetPosition", func(ctx context.Context) error {
		return m.w.ctrl.Seek(ctx, positionOf(positionMs))
	})
}

// SetRepeat sets the repeat mode.
//
// Parameters:
//   - mode: off, all or one.
//
// Returns:
//   - *dbus.Error: InvalidArgs for another mode, or the command's failure.
func (m methods) SetRepeat(mode string) *dbus.Error {
	for _, each := range []playback.Repeat{playback.RepeatOff, playback.RepeatAll, playback.RepeatOne} {
		if each.String() == mode {
			return m.run("SetRepeat", func(ctx context.Context) error {
				return m.w.ctrl.SetRepeat(ctx, each)
			})
		}
	}

	return dbus.NewError(errInvalidArgs, []any{"repeat mode is off, all or one"})
}

// SetShuffle turns shuffle mode on or off.
//
// Parameters:
//   - on: whether shuffle mode is on.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) SetShuffle(on bool) *dbus.Error {
	return m.run("SetShuffle", func(ctx context.Context) error {
		return m.w.ctrl.SetShuffle(ctx, on)
	})
}

// SetVolume sets the output gain.
//
// Parameters:
//   - volume: the gain from 0 to 1. A value outside is taken as the nearest end, and NaN as 0.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) SetVolume(volume float64) *dbus.Error {
	return m.run("SetVolume", func(ctx context.Context) error {
		return m.w.ctrl.SetVolume(ctx, min(max(numberOr0(volume), 0), 1))
	})
}

// Toggle pauses when playing and resumes otherwise.
//
// Returns:
//   - *dbus.Error: the command's failure.
func (m methods) Toggle() *dbus.Error {
	return m.run("Toggle", m.w.ctrl.Toggle)
}

// run runs a command under the object's lifetime, for at most 5 seconds. A failure reaches the
// caller without its detail, which the log keeps.
//
// Parameters:
//   - method: the method the caller called, for the log.
//   - command: the command.
//
// Returns:
//   - *dbus.Error: the command's failure, or nil.
func (m methods) run(method string, command func(ctx context.Context) error) *dbus.Error {
	ctx, cancel := context.WithTimeout(m.w.ctx, commandTimeout)
	defer cancel()

	err := command(ctx)
	if err != nil {
		return bus.Failed(err, method, m.w.log)
	}

	return nil
}

// notServing returns the error of Open and Quit in a gofi that runs its own TUI.
//
// Returns:
//   - *dbus.Error: NotSupported.
func notServing() *dbus.Error {
	return dbus.NewError(errNotSupported, []any{"gofi runs its own TUI, which it opens and quits itself"})
}

// positionOf returns a position a caller sent in milliseconds. A negative one or NaN is taken
// as 0. One past the longest duration is taken as that duration, since converting it to an
// integer would overflow.
//
// Parameters:
//   - positionMs: the position in milliseconds.
//
// Returns:
//   - [time.Duration]: the position.
func positionOf(positionMs float64) time.Duration {
	positionMs = max(numberOr0(positionMs), 0)
	if positionMs >= maxPositionMs {
		return math.MaxInt64
	}

	return time.Duration(positionMs * float64(time.Millisecond))
}

// numberOr0 returns a number a caller sent, or 0 for NaN, which min and max pass on.
//
// Parameters:
//   - value: the number.
//
// Returns:
//   - float64: the number, or 0.
func numberOr0(value float64) float64 {
	if math.IsNaN(value) {
		return 0
	}

	return value
}

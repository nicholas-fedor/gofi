// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// D-Bus error names.
const (
	// errFailed reports a command the controller could not carry out.
	errFailed = "org.freedesktop.DBus.Error.Failed"
	// errInvalidArgs reports a value of the wrong type or range.
	errInvalidArgs = "org.freedesktop.DBus.Error.InvalidArgs"
	// errNotSupported reports a method gofi does not offer.
	errNotSupported = "org.freedesktop.DBus.Error.NotSupported"
	// errReadOnly reports a Set of a property clients cannot write.
	errReadOnly = "org.freedesktop.DBus.Error.PropertyReadOnly"
	// errUnknownInterface reports an interface the object does not have.
	errUnknownInterface = "org.freedesktop.DBus.Error.UnknownInterface"
	// errUnknownProperty reports a property the interface does not have.
	errUnknownProperty = "org.freedesktop.DBus.Error.UnknownProperty"
)

// logMethod is the log key that names the method a failure came from.
const logMethod = "method"

// rootMethods returns the methods of the org.mpris.MediaPlayer2 interface. Under gofi serve,
// Raise opens the TUI and Quit stops gofi serve. A gofi that runs its own TUI has no window to
// raise and quits only from the TUI. There both do nothing, as CanRaise and CanQuit say.
//
// Returns:
//   - map[string]any: the methods by name.
func (s *server) rootMethods(ctx context.Context) map[string]any {
	return map[string]any{
		"Raise": func() *dbus.Error { return s.raise(ctx) },
		"Quit":  func() *dbus.Error { return s.quit() },
	}
}

// raise opens the TUI of gofi serve. A gofi that runs its own TUI raises nothing, as CanRaise
// says.
//
// Parameters:
//   - ctx: bounds the opening.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (s *server) raise(ctx context.Context) *dbus.Error {
	if s.app == nil {
		return nil
	}

	err := s.app.Raise(ctx)
	if err != nil {
		s.log.Warn().Err(err).Str(logMethod, "Raise").Msg("media control failed")

		return dbus.NewError(errFailed, []any{err.Error()})
	}

	return nil
}

// quit stops gofi serve. A gofi that runs its own TUI quits from it alone, as CanQuit says.
//
// Returns:
//   - *dbus.Error: always nil.
func (s *server) quit() *dbus.Error {
	if s.app != nil {
		s.app.Quit()
	}

	return nil
}

// playerMethods returns the methods of the org.mpris.MediaPlayer2.Player interface.
//
// Parameters:
//   - ctx: bounds every controller command.
//
// Returns:
//   - map[string]any: the methods by name.
func (s *server) playerMethods(ctx context.Context) map[string]any {
	return map[string]any{
		"Next":      func() *dbus.Error { return s.command(ctx, "Next", s.ctrl.Next) },
		"Previous":  func() *dbus.Error { return s.command(ctx, "Previous", s.ctrl.Prev) },
		"Pause":     func() *dbus.Error { return s.command(ctx, "Pause", s.ctrl.Pause) },
		"PlayPause": func() *dbus.Error { return s.command(ctx, "PlayPause", s.ctrl.Toggle) },
		"Stop":      func() *dbus.Error { return s.command(ctx, "Stop", s.ctrl.Stop) },
		"Play":      func() *dbus.Error { return s.command(ctx, "Play", s.ctrl.Resume) },
		"Seek":      func(offset int64) *dbus.Error { return s.seekBy(ctx, offset) },
		"SetPosition": func(track dbus.ObjectPath, position int64) *dbus.Error {
			return s.setPosition(ctx, track, position)
		},
		"OpenUri": func(string) *dbus.Error {
			return dbus.NewError(errNotSupported, []any{"gofi opens no URIs"})
		},
	}
}

// propertyMethods returns the methods of the org.freedesktop.DBus.Properties interface. Reads
// come from the latest snapshot, and writes are controller commands.
//
// Parameters:
//   - ctx: bounds every controller command.
//
// Returns:
//   - map[string]any: the methods by name.
func (s *server) propertyMethods(ctx context.Context) map[string]any {
	return map[string]any{
		"Get": func(iface, name string) (dbus.Variant, *dbus.Error) {
			props, err := s.props(iface)
			if err != nil {
				return dbus.Variant{}, err
			}

			value, ok := props[name]
			if !ok {
				return dbus.Variant{}, dbus.NewError(errUnknownProperty, []any{name})
			}

			return value, nil
		},
		"GetAll": s.props,
		"Set": func(iface, name string, value dbus.Variant) *dbus.Error {
			return s.set(ctx, iface, name, value)
		},
	}
}

// command runs a controller command for a client. A command with nothing to act on does
// nothing, as the spec has it. Other failures are logged and reported without their detail.
//
// Parameters:
//   - ctx: bounds the command.
//   - method: the method or property the client called, for the log.
//   - run: the command.
//
// Returns:
//   - *dbus.Error: the failure for the client, or nil.
func (s *server) command(ctx context.Context, method string, run func(context.Context) error) *dbus.Error {
	err := run(ctx)
	if err == nil || errors.Is(err, playback.ErrNothingPlaying) || errors.Is(err, playback.ErrNotFound) {
		return nil
	}

	s.log.Debug().Err(err).Str(logMethod, method).Msg("media control failed")

	return dbus.NewError(errFailed, []any{"gofi could not do that"})
}

// props returns the properties of iface.
//
// Parameters:
//   - iface: the interface name.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
//   - *dbus.Error: the interface is not one of the object's.
func (s *server) props(iface string) (map[string]dbus.Variant, *dbus.Error) {
	switch iface {
	case ifaceRoot:
		return rootProps(s.app), nil
	case ifacePlayer:
		return s.player(s.latest.Load()), nil
	default:
		return nil, dbus.NewError(errUnknownInterface, []any{iface})
	}
}

// seekBy moves the current entry by offset. Moving before the start goes to the start, and
// moving past the end plays the next entry, as the spec has it.
//
// Parameters:
//   - ctx: bounds the command.
//   - offset: the microseconds to move, back when negative.
//
// Returns:
//   - *dbus.Error: the failure for the client, or nil.
func (s *server) seekBy(ctx context.Context, offset int64) *dbus.Error {
	st := s.latest.Load()
	if !canSeek(st, st.Index()) {
		return nil
	}

	target := st.Position + fromMicros(offset)
	if target >= st.Duration {
		return s.command(ctx, "Seek", s.ctrl.Next)
	}

	return s.command(ctx, "Seek", func(ctx context.Context) error {
		return s.ctrl.Seek(ctx, max(target, 0))
	})
}

// setPosition moves the current entry to position. A stale track ID, or a position outside the
// entry, does nothing, as the spec has it.
//
// Parameters:
//   - ctx: bounds the command.
//   - track: the track ID the client means.
//   - position: the microseconds from the start.
//
// Returns:
//   - *dbus.Error: the failure for the client, or nil.
func (s *server) setPosition(ctx context.Context, track dbus.ObjectPath, position int64) *dbus.Error {
	st := s.latest.Load()

	idx := st.Index()
	if !canSeek(st, idx) || track != trackID(st.Queue[idx].ID) || position < 0 {
		return nil
	}

	target := fromMicros(position)
	if target > st.Duration {
		return nil
	}

	return s.command(ctx, "SetPosition", func(ctx context.Context) error { return s.ctrl.Seek(ctx, target) })
}

// set changes a writable player property through the controller. The change reaches clients
// with the snapshot that follows, as the controller made it.
//
// Parameters:
//   - ctx: bounds the command.
//   - iface: the interface name.
//   - name: the property name.
//   - value: the new value.
//
// Returns:
//   - *dbus.Error: the failure for the client, or nil.
func (s *server) set(ctx context.Context, iface, name string, value dbus.Variant) *dbus.Error {
	props, err := s.props(iface)
	if err != nil {
		return err
	}

	if _, ok := props[name]; !ok {
		return dbus.NewError(errUnknownProperty, []any{name})
	}

	if iface != ifacePlayer {
		return dbus.NewError(errReadOnly, []any{name})
	}

	run, err := s.setter(name, value.Value())
	if err != nil {
		return err
	}

	return s.command(ctx, name, run)
}

// setter returns the controller command that writes a player property.
//
// Parameters:
//   - name: the property name.
//   - value: the new value.
//
// Returns:
//   - func(context.Context) error: the command.
//   - *dbus.Error: the property is read-only, or value does not suit it.
func (s *server) setter(name string, value any) (func(context.Context) error, *dbus.Error) {
	var (
		run   func(context.Context) error
		valid bool
	)

	switch name {
	case propVolume:
		run, valid = bind(value, s.ctrl.SetVolume)
	case propShuffle:
		run, valid = bind(value, s.ctrl.SetShuffle)
	case propLoop:
		var mode playback.Repeat

		mode, valid = repeatMode(value)
		run = func(ctx context.Context) error { return s.ctrl.SetRepeat(ctx, mode) }
	case propRate:
		run, valid = bind(value, s.setRate)
	default:
		return nil, dbus.NewError(errReadOnly, []any{name})
	}

	if !valid {
		return nil, dbus.NewError(errInvalidArgs, []any{"wrong value for " + name})
	}

	return run, nil
}

// setRate pauses for a rate of 0, as the spec has it. gofi plays at the normal rate only, so
// every other rate changes nothing.
//
// Parameters:
//   - ctx: bounds the command.
//   - rate: the rate a client set.
//
// Returns:
//   - error: the controller failure.
func (s *server) setRate(ctx context.Context, rate float64) error {
	if rate > 0 {
		return nil
	}

	err := s.ctrl.Pause(ctx)
	if err != nil {
		return fmt.Errorf("pause for rate 0: %w", err)
	}

	return nil
}

// bind returns a command that runs run with value, when value has the type run takes.
//
// Parameters:
//   - value: the value a client sent.
//   - run: the controller command that takes it.
//
// Returns:
//   - func(context.Context) error: the command.
//   - bool: whether value has the type run takes.
func bind[T any](value any, run func(context.Context, T) error) (func(context.Context) error, bool) {
	typed, ok := value.(T)

	return func(ctx context.Context) error { return run(ctx, typed) }, ok
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"maps"
	"slices"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
)

// root serves the methods of the org.mpris.MediaPlayer2 interface. Under gofi serve, Raise
// opens the TUI and Quit stops gofi serve. A gofi that runs its own TUI has no window to raise
// and quits only from the TUI. There both do nothing, as CanRaise and CanQuit say.
type root struct {
	// s is the player.
	s *server
}

// player serves the methods of the org.mpris.MediaPlayer2.Player interface, as controller
// commands bounded by the player's lifetime.
type player struct {
	// s is the player.
	s *server
}

// properties serves the org.freedesktop.DBus.Properties interface. Reads come from the latest
// snapshot, and writes are controller commands.
type properties struct {
	// s is the player.
	s *server
}

// emitsNever annotates a property whose changes PropertiesChanged never carries, such as the
// position, which clients read when they need it.
const emitsNever = "org.freedesktop.DBus.Property.EmitsChangedSignal"

// Quit stops gofi serve.
//
// Returns:
//   - *dbus.Error: always nil.
func (r root) Quit() *dbus.Error {
	return r.s.quit()
}

// Raise opens the TUI of gofi serve.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (r root) Raise() *dbus.Error {
	return r.s.raise(r.s.ctx)
}

// Next plays the following entry.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) Next() *dbus.Error {
	return p.s.command(p.s.ctx, "Next", p.s.ctrl.Next)
}

// OpenURI is not offered: gofi opens no URIs. The bus names it OpenUri.
//
// Returns:
//   - *dbus.Error: NotSupported.
func (player) OpenURI(string) *dbus.Error {
	return dbus.NewError(errNotSupported, []any{"gofi opens no URIs"})
}

// Pause pauses playback.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) Pause() *dbus.Error {
	return p.s.command(p.s.ctx, "Pause", p.s.ctrl.Pause)
}

// Play resumes or starts playback.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) Play() *dbus.Error {
	return p.s.command(p.s.ctx, "Play", p.s.ctrl.Resume)
}

// PlayPause pauses when playing and resumes otherwise.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) PlayPause() *dbus.Error {
	return p.s.command(p.s.ctx, "PlayPause", p.s.ctrl.Toggle)
}

// Previous restarts the current entry or plays the preceding one.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) Previous() *dbus.Error {
	return p.s.command(p.s.ctx, "Previous", p.s.ctrl.Prev)
}

// SeekBy moves the current entry by offset microseconds. The bus names it Seek.
//
// Parameters:
//   - offset: the microseconds to move, back when negative.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) SeekBy(offset int64) *dbus.Error {
	return p.s.seekBy(p.s.ctx, offset)
}

// SetPosition moves the current entry to position microseconds.
//
// Parameters:
//   - track: the track ID the client means.
//   - position: the microseconds from the start.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) SetPosition(track dbus.ObjectPath, position int64) *dbus.Error {
	return p.s.setPosition(p.s.ctx, track, position)
}

// Stop stops playback.
//
// Returns:
//   - *dbus.Error: the failure, or nil.
func (p player) Stop() *dbus.Error {
	return p.s.command(p.s.ctx, "Stop", p.s.ctrl.Stop)
}

// Get reads one property.
//
// Parameters:
//   - iface: the interface name.
//   - name: the property name.
//
// Returns:
//   - dbus.Variant: the value.
//   - *dbus.Error: an interface or a property the object does not have.
func (p properties) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	props, err := p.s.props(iface)
	if err != nil {
		return dbus.Variant{}, err
	}

	value, ok := props[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError(errUnknownProperty, []any{name})
	}

	return value, nil
}

// GetAll reads every property of an interface.
//
// Parameters:
//   - iface: the interface name.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
//   - *dbus.Error: an interface the object does not have.
func (p properties) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	return p.s.props(iface)
}

// Set writes a property, as a controller command.
//
// Parameters:
//   - iface: the interface name.
//   - name: the property name.
//   - value: the new value.
//
// Returns:
//   - *dbus.Error: the failure for the client, or nil.
func (p properties) Set(iface, name string, value dbus.Variant) *dbus.Error {
	return p.s.set(p.s.ctx, iface, name, value)
}

// interfaces returns the player object's interfaces, each described from what it serves: the
// methods from the values that serve them, and the properties from the maps a read answers
// from, each read-write when the setter takes it. Position is marked as never in
// PropertiesChanged, as the spec has it.
//
// Returns:
//   - []bus.Interface: the interfaces, for [bus.Export].
func (s *server) interfaces() []bus.Interface {
	seeked := introspect.Signal{
		Name: "Seeked", Annotations: nil,
		Args: []introspect.Arg{{Name: "Position", Type: "x", Direction: ""}},
	}

	return []bus.Interface{
		{Value: properties{s: s}, Renamed: nil, Introspection: prop.IntrospectData},
		{Value: root{s: s}, Renamed: nil, Introspection: introspect.Interface{
			Name: ifaceRoot, Methods: introspect.Methods(root{s: s}), Signals: nil,
			Properties: s.described(rootProps(s.app)), Annotations: nil,
		}},
		{
			Value: player{s: s}, Renamed: map[string]string{"OpenURI": "OpenUri", "SeekBy": "Seek"},
			Introspection: introspect.Interface{
				Name: ifacePlayer, Methods: introspect.Methods(player{s: s}), Signals: []introspect.Signal{seeked},
				Properties: s.described(s.player(s.latest.Load())), Annotations: nil,
			},
		},
		{Value: nil, Renamed: nil, Introspection: introspect.Interface{
			Name: ExtensionName, Methods: nil, Signals: nil,
			Properties: s.described(extension(s.latest.Load(), s.anchor.Load(), s.names)), Annotations: nil,
		}},
	}
}

// described describes properties by name, type and access, in name order.
//
// Parameters:
//   - props: the properties, as a read answers them.
//
// Returns:
//   - []introspect.Property: their descriptions.
func (s *server) described(props map[string]dbus.Variant) []introspect.Property {
	described := make([]introspect.Property, 0, len(props))

	for _, name := range slices.Sorted(maps.Keys(props)) {
		access := "read"

		_, refused := s.setter(name, props[name].Value())
		if refused == nil {
			access = "readwrite"
		}

		var notes []introspect.Annotation

		if name == propPosition {
			notes = []introspect.Annotation{{Name: emitsNever, Value: "false"}}
		}

		described = append(described, introspect.Property{
			Name: name, Type: props[name].Signature().String(), Access: access, Annotations: notes,
		})
	}

	return described
}

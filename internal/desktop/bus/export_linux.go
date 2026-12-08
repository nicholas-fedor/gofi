// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"encoding/xml"
	"fmt"
	"slices"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/rs/zerolog"
)

// Interface is one interface of an object: the value that serves its methods, and its
// description for clients that introspect the object.
type Interface struct {
	// Value serves the interface's methods, as godbus exports a value, or is nil for an interface
	// served apart from Export, such as the properties that prop.Export serves.
	Value any
	// Renamed maps a method's Go name to the name it has on the bus, for a method whose bus name
	// Go cannot use, such as one that would read as the io.Seeker method, or nil.
	Renamed map[string]string
	// Introspection describes the interface by the methods' Go names. Its Name field is the
	// interface's name.
	Introspection introspect.Interface
}

// ifaceIntrospectable is the standard introspection interface.
const ifaceIntrospectable = "org.freedesktop.DBus.Introspectable"

// The answer to a method call gofi could not carry out.
const (
	// failedName is the D-Bus error name a client reads.
	failedName = "org.freedesktop.DBus.Error.Failed"
	// failedCopy is what the client reads of it.
	failedCopy = "gofi could not do that"
)

// Log keys.
const (
	// logSignal is the key of a signal, by its interface and member.
	logSignal = "signal"
	// logMethod is the key of a method a client called.
	logMethod = "method"
)

// Export puts an object on conn: the methods of each interface that has a value, under their
// names on the bus, and an Introspectable that describes them all, after the standard
// introspection interface itself.
//
// Parameters:
//   - conn: the bus connection.
//   - path: the object's path.
//   - ifaces: the object's interfaces.
//
// Returns:
//   - func(): takes the object off conn: every interface Export put there or was given, and its
//     introspection.
//   - error: the export failure, after Export took back what it put on conn.
func Export(conn *dbus.Conn, path dbus.ObjectPath, ifaces ...Interface) (func(), error) {
	names := make([]string, 0, len(ifaces)+1)
	node := &introspect.Node{
		XMLName: xml.Name{Space: "", Local: ""}, Name: string(path),
		Interfaces: []introspect.Interface{introspect.IntrospectData}, Children: nil,
	}

	undo := func() { unexport(conn, path, names...) }

	for _, iface := range ifaces {
		name := iface.Introspection.Name

		names = append(names, name)
		node.Interfaces = append(node.Interfaces, iface.described())

		if iface.Value == nil {
			continue
		}

		err := conn.ExportWithMap(iface.Value, iface.Renamed, path, name)
		if err != nil {
			undo()

			return nil, fmt.Errorf("export %s: %w", name, err)
		}
	}

	names = append(names, ifaceIntrospectable)

	err := conn.Export(introspect.NewIntrospectable(node), path, ifaceIntrospectable)
	if err != nil {
		undo()

		return nil, fmt.Errorf("export the introspection of %s: %w", path, err)
	}

	return undo, nil
}

// described returns the interface's description, with each method under its name on the bus.
//
// Returns:
//   - introspect.Interface: the description.
func (i *Interface) described() introspect.Interface {
	described := i.Introspection

	described.Methods = slices.Clone(described.Methods)

	for at, method := range described.Methods {
		if renamed, ok := i.Renamed[method.Name]; ok {
			described.Methods[at].Name = renamed
		}
	}

	return described
}

// Emit sends a signal from an object. A signal that cannot be sent is logged at debug level and
// dropped, because clients read the object's state again when they need it.
//
// Parameters:
//   - conn: the bus connection.
//   - path: the object's path.
//   - signal: the interface and member, such as org.mpris.MediaPlayer2.Player.Seeked.
//   - log: receives a failure.
//   - values: the signal's arguments.
func Emit(conn *dbus.Conn, path dbus.ObjectPath, signal string, log *zerolog.Logger, values ...any) {
	err := conn.Emit(path, signal, values...)
	if err != nil {
		log.Debug().Err(err).Str(logSignal, signal).Msg("could not send a bus signal")
	}
}

// unexport takes an object's interfaces off the connection, which other integrations may still
// use after the one that exported them stops.
//
// Parameters:
//   - conn: the bus connection.
//   - path: the object's path.
//   - ifaces: the interfaces exported there.
func unexport(conn *dbus.Conn, path dbus.ObjectPath, ifaces ...string) {
	for _, iface := range ifaces {
		_ = conn.Export(nil, path, iface) //nolint:errcheck // godbus refuses only an invalid path.
	}
}

// Failed answers a client whose method call failed. The client reads only that gofi could not do
// it, because the failure's detail can name files and addresses, and any process on the session
// bus can call. The log keeps the detail, at warning level.
//
// Parameters:
//   - err: the failure.
//   - method: the method the client called, for the log.
//   - log: receives the failure.
//
// Returns:
//   - *dbus.Error: the error for the client.
func Failed(err error, method string, log *zerolog.Logger) *dbus.Error {
	log.Warn().Err(err).Str(logMethod, method).Msg("a desktop control failed")

	return dbus.NewError(failedName, []any{failedCopy})
}

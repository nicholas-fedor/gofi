// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// widget is gofi's bus object for its Plasma widget, following the playback snapshots.
type widget struct {
	// ctx bounds the commands the widget starts.
	ctx context.Context //nolint:containedctx // Each method call runs under the object's lifetime.
	// ctrl receives the commands.
	ctrl Controller
	// app opens the TUI and quits gofi serve, or is nil.
	app App
	// art finds the covers' files, or is nil.
	art ArtFinder
	// now tells the time of each snapshot.
	now func() time.Time
	// log receives the failures.
	log *zerolog.Logger
	// props are the object's properties.
	props *prop.Properties
	// sent decides which snapshots go out.
	sent publisher
}

// The object, its property and the waits.
const (
	// objectPath is the object.
	objectPath dbus.ObjectPath = "/com/nickfedor/Gofi1"
	// propSnapshot is the property that holds the snapshot.
	propSnapshot = "Snapshot"
	// introspectable is the standard introspection interface.
	introspectable = "org.freedesktop.DBus.Introspectable"
	// ifaceProperties is the standard properties interface, which carries the Snapshot property.
	ifaceProperties = "org.freedesktop.DBus.Properties"
	// commandTimeout bounds a command the widget starts.
	commandTimeout = 5 * time.Second
)

// errSignal is the failure to signal a changed snapshot.
var errSignal = errors.New("signal the snapshot")

// parents are the nodes above the object, so busctl tree can walk down to it.
var parents = []struct{ path, child string }{
	{path: "/", child: "com"},
	{path: "/com", child: "nickfedor"},
	{path: "/com/nickfedor", child: "Gofi1"},
}

// Run puts gofi on the shared session bus connection as [BusName] until states closes or ctx is
// canceled. The object has a Snapshot property that holds what plays in JSON and changes as
// playback changes. It also has the methods the widget's controls call. It claims the name once
// the object is exported, so a widget that sees the name finds the object. When it stops, it
// releases the name and takes the object off the connection, which stays open for the other
// integrations.
//
// Parameters:
//   - ctx: cancellation for the object.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: the bus or export failure, or [bus.ErrNameTaken].
func (o *Object) Run(ctx context.Context, states <-chan playback.State) error {
	conn, err := o.session.Conn(ctx)
	if err != nil {
		return fmt.Errorf("widget: %w", err)
	}

	w := &widget{
		ctx: ctx, ctrl: o.ctrl, app: o.app, art: o.art, now: time.Now, log: o.log, props: nil,
		sent: publisher{last: snapshot{}, still: "", published: false},
	}

	return w.serve(conn, states)
}

// export puts the object, its Snapshot property and their introspection on the bus.
//
// Parameters:
//   - conn: the session bus.
//   - first: the first snapshot.
//
// Returns:
//   - error: the export failure.
func (w *widget) export(conn *dbus.Conn, first *snapshot) error {
	json, err := first.encode()
	if err != nil {
		return err
	}

	calls := methods{w: w}

	err = conn.Export(calls, objectPath, BusName)
	if err != nil {
		return fmt.Errorf("export the methods: %w", err)
	}

	props, err := prop.Export(conn, objectPath, prop.Map{BusName: {
		propSnapshot: {Value: json, Writable: false, Emit: prop.EmitTrue, Callback: nil},
	}})
	if err != nil {
		return fmt.Errorf("export the properties: %w", err)
	}

	w.props = props

	return exportIntrospection(conn, &introspect.Interface{
		Name: BusName, Methods: introspect.Methods(calls), Signals: nil,
		Properties: props.Introspection(BusName), Annotations: nil,
	})
}

// missed logs a snapshot that did not go out, and offers the next one in any case.
//
// Parameters:
//   - err: why it did not go out.
func (w *widget) missed(err error) {
	w.sent.published = false
	w.log.Debug().Err(err).Msg("could not update the widget's snapshot")
}

// publish sets the Snapshot property for a playback snapshot, when the widget is to hear of it.
// A failure is logged, and the next change offers the snapshot again.
//
// Parameters:
//   - st: the playback snapshot.
func (w *widget) publish(st *playback.State) {
	snap := snapshotOf(st, w.art, w.now(), w.app != nil)

	due, err := w.sent.due(&snap)
	if err == nil && due {
		err = w.set(&snap)
	}

	if err != nil {
		w.missed(err)
	}
}

// serve runs the object on conn, as Run does.
//
// Parameters:
//   - conn: the session bus.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: the export or name failure, or [bus.ErrLost] once the connection closes.
func (w *widget) serve(conn *dbus.Conn, states <-chan playback.State) error {
	first, ok := <-states
	if !ok {
		return nil
	}

	snap := snapshotOf(&first, w.art, w.now(), w.app != nil)

	_, err := w.sent.due(&snap)
	if err != nil {
		return err
	}

	defer unexport(conn)

	err = w.export(conn, &snap)
	if err != nil {
		return fmt.Errorf("widget: %w", err)
	}

	name, err := bus.Own(w.ctx, conn, BusName)
	if err != nil {
		return fmt.Errorf("widget: %w", err)
	}

	defer bus.Release(w.ctx, conn, name, w.log)

	lost := conn.Context().Done()

	for {
		select {
		case <-lost:
			return fmt.Errorf("widget: %w", bus.ErrLost)
		case st, ok := <-states:
			if !ok {
				return nil
			}

			w.publish(&st)
		}
	}
}

// set sets the Snapshot property, which signals the change. A signal that cannot be sent, as on
// a connection that closed, is logged.
//
// Parameters:
//   - snap: the snapshot.
//
// Returns:
//   - error: the encoding failure.
func (w *widget) set(snap *snapshot) error {
	json, err := snap.encode()
	if err != nil {
		return err
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			w.missed(fmt.Errorf("%w: %v", errSignal, recovered))
		}
	}()

	w.props.SetMust(BusName, propSnapshot, json)

	return nil
}

// exportIntrospection describes the object and the nodes above it.
//
// Parameters:
//   - conn: the session bus.
//   - iface: the object's own interface.
//
// Returns:
//   - error: the export failure.
func exportIntrospection(conn *dbus.Conn, iface *introspect.Interface) error {
	name := xml.Name{Space: "", Local: ""}
	node := &introspect.Node{
		XMLName: name, Name: string(objectPath),
		Interfaces: []introspect.Interface{introspect.IntrospectData, prop.IntrospectData, *iface},
		Children:   nil,
	}

	err := conn.Export(introspect.NewIntrospectable(node), objectPath, introspectable)
	if err != nil {
		return fmt.Errorf("export the introspection: %w", err)
	}

	for _, parent := range parents {
		child := introspect.Node{XMLName: name, Name: parent.child, Interfaces: nil, Children: nil}
		above := &introspect.Node{
			XMLName: name, Name: parent.path, Interfaces: nil, Children: []introspect.Node{child},
		}

		err = conn.Export(introspect.NewIntrospectable(above), dbus.ObjectPath(parent.path), introspectable)
		if err != nil {
			return fmt.Errorf("export the introspection of %s: %w", parent.path, err)
		}
	}

	return nil
}

// unexport takes the object and the nodes above it off the connection.
//
// Parameters:
//   - conn: the session bus.
func unexport(conn *dbus.Conn) {
	bus.Unexport(conn, objectPath, BusName, ifaceProperties, introspectable)

	for _, parent := range parents {
		bus.Unexport(conn, dbus.ObjectPath(parent.path), introspectable)
	}
}

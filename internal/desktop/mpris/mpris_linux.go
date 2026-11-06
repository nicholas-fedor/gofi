// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// server exports one player on a bus connection.
type server struct {
	// ctrl receives the commands.
	ctrl Player
	// conn is the bus connection.
	conn *dbus.Conn
	// log receives the failures no client hears of.
	log *zerolog.Logger
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// art finds the file of the current entry's cover, or is nil to show none.
	art ArtFinder
	// now tells the time between snapshots, for telling seeks from playing.
	now func() time.Time
	// latest is the latest snapshot, which every property is read from.
	latest atomic.Pointer[playback.State]
}

// Bus names, paths and interfaces.
const (
	// busName is the name a single gofi owns.
	busName = "org.mpris.MediaPlayer2.gofi"
	// objectPath is where the player lives.
	objectPath dbus.ObjectPath = "/org/mpris/MediaPlayer2"
	// ifaceRoot is the MPRIS root interface.
	ifaceRoot = "org.mpris.MediaPlayer2"
	// ifacePlayer is the MPRIS player interface.
	ifacePlayer = "org.mpris.MediaPlayer2.Player"
	// ifaceProps is the standard properties interface.
	ifaceProps = "org.freedesktop.DBus.Properties"
	// ifaceIntrospect is the standard introspection interface.
	ifaceIntrospect = "org.freedesktop.DBus.Introspectable"
)

// Run puts gofi in the desktop's media controls on the shared session bus connection until
// states closes or ctx is canceled. Then it releases the bus name and takes the player off the
// connection, which stays open for the other integrations.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: a failure wrapping [bus.ErrUnreachable] when the session has no bus, [bus.ErrLost]
//     when the connection closed under the player, or the export failure.
func (m *MediaControls) Run(ctx context.Context, states <-chan playback.State) error {
	conn, err := m.session.Conn(ctx)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	return m.serve(ctx, conn, states)
}

// serve exports the player on conn and follows states until it closes or ctx is canceled. Then it
// releases the bus name and takes the player off conn, which it leaves open.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - conn: the bus connection.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: the export failure.
func (m *MediaControls) serve(ctx context.Context, conn *dbus.Conn, states <-chan playback.State) error {
	first, ok := <-states
	if !ok {
		return nil
	}

	srv := &server{
		ctrl: m.ctrl, conn: conn, log: m.log, app: m.app, art: m.art, now: time.Now,
		latest: atomic.Pointer[playback.State]{},
	}
	srv.latest.Store(&first)

	defer bus.Unexport(conn, objectPath, ifaceRoot, ifacePlayer, ifaceProps, ifaceIntrospect)

	err := srv.export(ctx)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	// A second gofi on the bus takes the instance name the spec allows.
	name, err := bus.Own(ctx, conn, busName, busName+".instance"+strconv.Itoa(os.Getpid()))
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	defer bus.Release(ctx, conn, name, m.log)

	err = srv.follow(states, &first)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	return nil
}

// export puts the player's interfaces on the object path.
//
// Parameters:
//   - ctx: bounds the commands the methods run.
//
// Returns:
//   - error: the export failure.
func (s *server) export(ctx context.Context) error {
	tables := map[string]map[string]any{
		ifaceRoot:   s.rootMethods(ctx),
		ifacePlayer: s.playerMethods(ctx),
		ifaceProps:  s.propertyMethods(ctx),
	}

	for iface, methods := range tables {
		err := s.conn.ExportMethodTable(methods, objectPath, iface)
		if err != nil {
			return fmt.Errorf("export %s: %w", iface, err)
		}
	}

	err := s.conn.Export(introspect.Introspectable(introspection), objectPath, ifaceIntrospect)
	if err != nil {
		return fmt.Errorf("export %s: %w", ifaceIntrospect, err)
	}

	return nil
}

// follow tells clients of every snapshot until the channel or the connection closes. It sends
// PropertiesChanged for the properties that changed and Seeked when the position jumped. A
// cover the art cache keeps only after the entry started shows with the next snapshot.
//
// Parameters:
//   - states: the subscription.
//   - first: the snapshot the properties start from.
//
// Returns:
//   - error: [bus.ErrLost] when the connection closed first.
func (s *server) follow(states <-chan playback.State, first *playback.State) error {
	before, beforeAt, props := first, s.now(), s.player(first)
	lost := s.conn.Context().Done()

	for {
		var st playback.State

		select {
		case <-lost:
			return bus.ErrLost
		case got, ok := <-states:
			if !ok {
				return nil
			}

			st = got
		}

		s.latest.Store(&st)

		now, next := s.now(), s.player(&st)

		changed := changes(props, next)
		if len(changed) > 0 {
			bus.Emit(s.conn, objectPath, ifaceProps+".PropertiesChanged", s.log, ifacePlayer, changed, []string{})
		}

		if seeked(before, &st, now.Sub(beforeAt)) {
			bus.Emit(s.conn, objectPath, ifacePlayer+".Seeked", s.log, st.Position.Microseconds())
		}

		before, beforeAt, props = &st, now, next
	}
}

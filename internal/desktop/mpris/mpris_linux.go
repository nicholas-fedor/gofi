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

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// server exports one player on a bus connection.
type server struct {
	// ctx bounds the commands clients start. It ends with the player.
	ctx context.Context //nolint:containedctx // The methods godbus calls take no context of their own.
	// ctrl receives the commands.
	ctrl Player
	// conn is the bus connection.
	conn *dbus.Conn
	// log receives the failures no client hears of.
	log *zerolog.Logger
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// art holds the covers, or is nil to show none.
	art Covers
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
		ctx: ctx, ctrl: m.ctrl, conn: conn, log: m.log, app: m.app, art: m.art,
		latest: atomic.Pointer[playback.State]{},
	}
	srv.latest.Store(&first)

	unexport, err := bus.Export(conn, objectPath, srv.interfaces()...)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	defer unexport()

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

// follow tells clients of every snapshot until the channel or the connection closes. It sends
// PropertiesChanged for the properties that changed and Seeked when the position moved other
// than by playing, as the controller counts it. A cover the art cache stores after the entry
// started shows as soon as the cache stores it, even while nothing plays.
//
// Parameters:
//   - states: the subscription.
//   - first: the snapshot the properties start from.
//
// Returns:
//   - error: [bus.ErrLost] when the connection closed first.
func (s *server) follow(states <-chan playback.State, first *playback.State) error {
	before, props := first, s.player(first)
	lost := s.conn.Context().Done()

	var stored <-chan struct{}

	if s.art != nil {
		stored = s.art.Stored(s.ctx)
	}

	for {
		select {
		case <-lost:
			return bus.ErrLost
		case _, open := <-stored:
			if !open {
				stored = nil

				continue
			}

			props = s.tell(props, s.latest.Load())
		case st, ok := <-states:
			if !ok {
				return nil
			}

			s.latest.Store(&st)

			props = s.tell(props, &st)

			if seeked(before, &st) {
				bus.Emit(s.conn, objectPath, ifacePlayer+".Seeked", s.log, st.Position.Microseconds())
			}

			before = &st
		}
	}
}

// tell sends PropertiesChanged for the player properties of st that differ from props.
//
// Parameters:
//   - props: the properties clients last heard of.
//   - st: the snapshot.
//
// Returns:
//   - map[string]dbus.Variant: st's properties, which clients now know.
func (s *server) tell(props map[string]dbus.Variant, st *playback.State) map[string]dbus.Variant {
	next := s.player(st)

	changed := changes(props, next)
	if len(changed) > 0 {
		bus.Emit(s.conn, objectPath, ifaceProps+".PropertiesChanged", s.log, ifacePlayer, changed, []string{})
	}

	return next
}

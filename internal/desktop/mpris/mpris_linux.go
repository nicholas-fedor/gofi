// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// server exports one player on a bus connection.
type server struct {
	// ctx bounds the commands clients start, and ends with the player.
	ctx context.Context //nolint:containedctx // The methods godbus calls take no context of their own.
	// ctrl receives the commands.
	ctrl playback.Transport
	// conn is the bus connection.
	conn *dbus.Conn
	// log receives the failures that clients are not told of.
	log *zerolog.Logger
	// app raises and quits gofi serve, or is nil for a gofi that runs its own TUI.
	app App
	// art holds the covers, or is nil to show none.
	art Covers
	// origins gives the origins the covers are kept by, and may be nil without covers.
	origins Origins
	// names gives each source its name, or is nil to name none.
	names Names
	// latest is the latest snapshot, which every property is read from.
	latest atomic.Pointer[playback.State]
	// anchor is where the extension last put the position.
	anchor atomic.Pointer[anchor]
	// now tells when a snapshot arrives, for the extension's anchor.
	now func() time.Time
}

// Bus names, paths, and interfaces.
const (
	// busName is the MPRIS name gofi takes when no other gofi on the bus has it.
	busName = "org.mpris.MediaPlayer2.gofi"
	// extensionName is gofi's well-known name on the session bus and the interface of the extension
	// beside MPRIS, which the Plasma widget reads.
	//
	// The D-Bus activation file and the systemd unit name it too.
	extensionName = "com.nickfedor.Gofi1"
	// objectPath is the path of the player object.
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

// propArtURL is the metadata entry with the URL of the current entry's cover.
const propArtURL = "mpris:artUrl"

// Run puts gofi in the desktop's media controls on the shared session bus connection until states
// closes or ctx is canceled.
//
// Then it releases the bus name and takes the player off the connection, which it leaves open for
// the other integrations.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - states: the snapshots, the current one first.
//
// Returns:
//   - error: a failure wrapping [followers.ErrUnavailable] when the session has no bus, [bus.ErrLost]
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
		ctx: ctx, ctrl: m.ctrl, conn: conn, log: m.log, app: m.app, art: m.art, origins: m.origins, names: m.names,
		latest: atomic.Pointer[playback.State]{}, anchor: atomic.Pointer[anchor]{}, now: time.Now,
	}
	srv.latest.Store(&first)
	srv.anchor.Store(anchored(nil, &first, srv.now()))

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

	// gofi's own name starts gofi serve through D-Bus activation, and the Plasma widget finds the
	// player by it. Another gofi on the bus keeps it, and this one runs on without it.
	own, err := bus.Own(ctx, conn, extensionName)
	if err == nil {
		defer bus.Release(ctx, conn, own, m.log)
	} else {
		m.log.Debug().Err(err).Msg("another gofi on the bus holds gofi's name")
	}

	err = srv.follow(states, &first)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	return nil
}

// follow tells clients of every snapshot until the channel or the connection closes.
//
// It sends PropertiesChanged for the properties that changed and Seeked when the position moved
// other than by playing. A cover the art cache stores after the entry started shows as soon as the
// cache stores it, even while nothing plays. A source that was edited, renamed, or removed shows at once too.
//
// Parameters:
//   - states: the subscription.
//   - first: the snapshot the properties start from.
//
// Returns:
//   - error: [bus.ErrLost] when the connection closed first.
func (s *server) follow(states <-chan playback.State, first *playback.State) error {
	before, props := first, s.told(first)
	lost := s.conn.Context().Done()

	stored, listed := s.watched()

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
		case _, open := <-listed:
			if !open {
				listed = nil

				continue
			}

			props = s.tell(props, s.latest.Load())
		case st, ok := <-states:
			if !ok {
				return nil
			}

			s.latest.Store(&st)
			s.anchor.Store(anchored(s.anchor.Load(), &st, s.now()))

			props = s.tell(props, &st)

			if seeked(before, &st) {
				bus.Emit(s.conn, objectPath, ifacePlayer+".Seeked", s.log, st.Position.Microseconds())
			}

			before = &st
		}
	}
}

// player returns the properties of the org.mpris.MediaPlayer2.Player interface for a snapshot, with
// the file URL of the current entry's cover in its metadata once the art cache keeps it.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
func (s *server) player(st *playback.State) map[string]dbus.Variant {
	props := playerProps(st)

	link, ok := artURL(st, s.art, s.origins)
	if !ok {
		return props
	}

	meta := metadata(st)

	meta[propArtURL] = dbus.MakeVariant(link)
	props[propMetadata] = dbus.MakeVariant(meta)

	return props
}

// tell sends PropertiesChanged for the properties of st that differ from props, one signal for each
// interface whose properties changed.
//
// Parameters:
//   - props: the properties clients last heard of, by interface.
//   - st: the snapshot.
//
// Returns:
//   - map[string]map[string]dbus.Variant: the snapshot's properties, which clients now know.
func (s *server) tell(props map[string]map[string]dbus.Variant, st *playback.State) map[string]map[string]dbus.Variant {
	next := s.told(st)

	for _, iface := range []string{ifacePlayer, extensionName} {
		changed := changes(props[iface], next[iface])
		if len(changed) > 0 {
			bus.Emit(s.conn, objectPath, ifaceProps+".PropertiesChanged", s.log, iface, changed, []string{})
		}
	}

	return next
}

// told returns the properties that PropertiesChanged tells of for st, by interface.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - map[string]map[string]dbus.Variant: the player's and the extension's properties.
func (s *server) told(st *playback.State) map[string]map[string]dbus.Variant {
	return map[string]map[string]dbus.Variant{
		ifacePlayer:   s.player(st),
		extensionName: extension(st, s.anchor.Load(), s.names),
	}
}

// watched subscribes to what changes the properties between snapshots.
//
// Returns:
//   - <-chan struct{}: receives once the art cache stores a cover, or nil without covers.
//   - <-chan source.Listing: receives the sources after each change, or nil without origins.
func (s *server) watched() (<-chan struct{}, <-chan source.Listing) {
	var (
		stored <-chan struct{}
		listed <-chan source.Listing
	)

	if s.art != nil {
		stored = s.art.Stored(s.ctx)
	}

	if s.origins != nil {
		listed = s.origins.Subscribe(s.ctx)
	}

	return stored, listed
}

// artURL returns the file URL of the current entry's cover, from the file the art cache keeps it
// in. It is never a server's URL because that would contain the server's address or its
// credentials.
//
// Parameters:
//   - st: the snapshot.
//   - covers: holds the covers, or nil.
//   - origins: gives the origins the covers are kept by, or nil without covers.
//
// Returns:
//   - string: the file URL.
//   - bool: whether the current entry's cover is kept in a file. It is also false without a current
//     entry, covers, or a cover, such as for a radio station that has no art, and for an entry of a removed
//     source.
func artURL(st *playback.State, covers Covers, origins Origins) (string, bool) {
	key, ref := st.Cover()
	if covers == nil || ref == "" {
		return "", false
	}

	from, ok := origins.Origin(key)
	if !ok {
		return "", false
	}

	path, ok := covers.Path(from, ref)
	if !ok || !filepath.IsAbs(path) {
		return "", false
	}

	return fileLink(path), true
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// server exports one player on a bus connection.
type server struct {
	// ctrl receives the commands.
	ctrl Controller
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
	// nameTimeout bounds claiming the bus name, and releasing it on the way out.
	nameTimeout = 2 * time.Second
)

// ErrNameTaken is returned when other players own both the bus name and the instance name.
var ErrNameTaken = errors.New("the MPRIS bus name is taken")

// Run puts gofi in the desktop's media controls until ctx is canceled, then releases the bus
// name.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - ctrl: the controller to watch and drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - log: receives the failures no client hears of.
//
// Returns:
//   - error: a failure wrapping [sessionbus.ErrUnreachable] when the session has no bus, or the
//     export or subscription failure.
func Run(ctx context.Context, ctrl Controller, art ArtFinder, app App, log *zerolog.Logger) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return serve(ctx, conn, ctrl, art, app, log)
}

// serve exports the player on conn and follows the controller until ctx is canceled or the
// controller stops.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - conn: the bus connection.
//   - ctrl: the controller to watch and drive.
//   - art: finds the file of the current entry's cover, or nil to show none.
//   - log: receives the failures no client hears of.
//
// Returns:
//   - error: the export or subscription failure.
func serve(ctx context.Context, conn *dbus.Conn, ctrl Controller, art ArtFinder, app App, log *zerolog.Logger) error {
	// Ending the context on return ends the subscription when the player fails to start.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	first, ok := <-states
	if !ok {
		return nil
	}

	srv := &server{
		ctrl: ctrl, conn: conn, log: log, app: app, art: art, now: time.Now, latest: atomic.Pointer[playback.State]{},
	}
	srv.latest.Store(&first)

	err = srv.export(ctx)
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	// ctx ending does not cut the claim short, so that a name the bus grants is always released.
	claimCtx, stopClaim := context.WithTimeout(context.WithoutCancel(ctx), nameTimeout)
	defer stopClaim()

	name, err := claim(claimCtx, conn, os.Getpid())
	if err != nil {
		return fmt.Errorf("media controls: %w", err)
	}

	defer srv.release(ctx, name)

	srv.follow(states, &first)

	return nil
}

// claim owns the player's bus name, or the instance name the spec allows when another player
// already owns it.
//
// Parameters:
//   - ctx: bounds the requests.
//   - conn: the bus connection.
//   - pid: the process ID that names the instance.
//
// Returns:
//   - string: the name owned.
//   - error: the request failure, or [ErrNameTaken].
func claim(ctx context.Context, conn *dbus.Conn, pid int) (string, error) {
	for _, name := range []string{busName, busName + ".instance" + strconv.Itoa(pid)} {
		var reply uint32

		err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.RequestName", 0,
			name, uint32(dbus.NameFlagDoNotQueue)).Store(&reply)
		if err != nil {
			return "", fmt.Errorf("request %s: %w", name, err)
		}

		if dbus.RequestNameReply(reply) == dbus.RequestNameReplyPrimaryOwner {
			return name, nil
		}
	}

	return "", ErrNameTaken
}

// emit sends a signal from the player. A signal that cannot be sent is logged and dropped,
// because clients read the properties again when they need them.
//
// Parameters:
//   - signal: the interface and member, such as org.mpris.MediaPlayer2.Player.Seeked.
//   - values: the signal's arguments.
func (s *server) emit(signal string, values ...any) {
	err := s.conn.Emit(objectPath, signal, values...)
	if err != nil {
		s.log.Debug().Err(err).Str(logMethod, signal).Msg("could not signal the media controls")
	}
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

// follow tells clients of every snapshot until the channel closes: PropertiesChanged for the
// properties that changed, and Seeked when the position jumped. A cover the art cache keeps
// only after the entry started shows with the next snapshot.
//
// Parameters:
//   - states: the subscription.
//   - first: the snapshot the properties start from.
func (s *server) follow(states <-chan playback.State, first *playback.State) {
	before, beforeAt, props := first, s.now(), s.player(first)

	for st := range states {
		s.latest.Store(&st)

		now, next := s.now(), s.player(&st)

		changed := changes(props, next)
		if len(changed) > 0 {
			s.emit(ifaceProps+".PropertiesChanged", ifacePlayer, changed, []string{})
		}

		if seeked(before, &st, now.Sub(beforeAt)) {
			s.emit(ifacePlayer+".Seeked", st.Position.Microseconds())
		}

		before, beforeAt, props = &st, now, next
	}
}

// release gives up the bus name. Closing the connection gives it up too, so a failure is only
// logged.
//
// Parameters:
//   - ctx: the player's context, which may have ended.
//   - name: the name owned.
func (s *server) release(ctx context.Context, name string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nameTimeout)
	defer cancel()

	err := s.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ReleaseName", 0, name).Err
	if err != nil {
		s.log.Debug().Err(err).Msg("could not release the media controls name")
	}
}

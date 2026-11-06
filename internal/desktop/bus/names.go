// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package bus

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"
)

// nameTimeout bounds owning a name, and releasing it.
const nameTimeout = 2 * time.Second

// ErrNameTaken is returned when other processes own every name an integration asks for.
var ErrNameTaken = errors.New("the bus name is taken")

// Own owns the first of names the bus grants at once. It never queues for a name another process
// owns, and it asks for the names in order, so the later ones are fallbacks, such as the
// instance name MPRIS allows. The requests run for at most 2 seconds and outlive ctx, so a name
// the bus grants is always known and can be released.
//
// Parameters:
//   - ctx: the caller's context, whose values the requests keep.
//   - conn: the bus connection.
//   - names: the names, the preferred one first.
//
// Returns:
//   - string: the name owned.
//   - error: the request failure, or [ErrNameTaken].
func Own(ctx context.Context, conn *dbus.Conn, names ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nameTimeout)
	defer cancel()

	for _, name := range names {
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

// Release gives up a name, for at most 2 seconds and even after ctx ended. The connection's
// closing gives it up too, so a failure is only logged at debug level.
//
// Parameters:
//   - ctx: the caller's context, which may have ended.
//   - conn: the bus connection.
//   - name: the name owned.
//   - log: receives a failure.
func Release(ctx context.Context, conn *dbus.Conn, name string, log *zerolog.Logger) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nameTimeout)
	defer cancel()

	err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ReleaseName", 0, name).Err
	if err != nil {
		log.Debug().Err(err).Str(logName, name).Msg("could not release the bus name")
	}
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

// Unexport takes an object's interfaces off the connection, so the connection can outlive the
// integration that exported them.
//
// Parameters:
//   - conn: the bus connection.
//   - path: the object's path.
//   - ifaces: the interfaces exported there.
func Unexport(conn *dbus.Conn, path dbus.ObjectPath, ifaces ...string) {
	for _, iface := range ifaces {
		_ = conn.Export(nil, path, iface) //nolint:errcheck // godbus refuses only an invalid path.
	}
}

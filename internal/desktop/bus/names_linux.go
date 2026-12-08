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

// How gofi takes a bus name.
const (
	// nameTimeout bounds a request for a name, and its release.
	nameTimeout = 2 * time.Second
	// logName is the key of a bus name.
	logName = "name"
)

// errNameTaken is returned when other processes own every name an integration requests.
var errNameTaken = errors.New("the bus name is taken")

// Own takes the first of the names that the bus grants at once.
//
// It never queues for a name another process owns, and it requests the names in order. The later
// names are fallbacks, such as the instance name MPRIS allows. The requests run for at most 2
// seconds, even after the context ends. A name the bus grants is then always known and can be
// released.
//
// Parameters:
//   - ctx: the caller's context, whose values the requests keep.
//   - conn: the bus connection.
//   - names: the names, the preferred one first.
//
// Returns:
//   - string: the name owned.
//   - error: the request failure, or a refusal of the names taken.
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

	return "", errNameTaken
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

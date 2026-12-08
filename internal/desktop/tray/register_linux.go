// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
)

// watchOwners asks the bus for the changes of the tray's owner.
//
// Parameters:
//   - ctx: bounds the match rule.
//   - conn: the session bus.
//
// Returns:
//   - chan *dbus.Signal: the NameOwnerChanged signals of the tray's name.
//   - error: the match rule's failure.
func watchOwners(ctx context.Context, conn *dbus.Conn) (chan *dbus.Signal, error) {
	err := conn.AddMatchSignalContext(ctx, ownerMatch()...)
	if err != nil {
		return nil, fmt.Errorf("watch the tray: %w", err)
	}

	owners := make(chan *dbus.Signal, signalBuffer)
	conn.Signal(owners)

	return owners, nil
}

// unwatchOwners stops watching the tray's owner. The shared connection then has no watch left
// from a tray icon that stopped. A failure is only logged, since the connection's closing ends the
// watch too.
//
// Parameters:
//   - ctx: the icon's context, which may have ended.
//   - conn: the session bus.
//   - owners: the channel watchOwners returned.
//   - log: receives a failure.
func unwatchOwners(ctx context.Context, conn *dbus.Conn, owners chan *dbus.Signal, log *zerolog.Logger) {
	conn.RemoveSignal(owners)

	err := conn.RemoveMatchSignalContext(context.WithoutCancel(ctx), ownerMatch()...)
	if err != nil {
		log.Debug().Err(err).Msg("could not stop watching the tray")
	}
}

// ownerMatch returns the match of a change of the tray's owner.
//
// Returns:
//   - []dbus.MatchOption: the match.
func ownerMatch() []dbus.MatchOption {
	return []dbus.MatchOption{
		dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, watcherName),
	}
}

// rejoin registers the item again with a tray that started anew, while it shows.
//
// Parameters:
//   - ctx: bounds the registration.
//   - signal: a change of the tray's owner.
func (t *tray) rejoin(ctx context.Context, signal *dbus.Signal) {
	if t.shown && appeared(signal) {
		t.register(ctx)
	}
}

// show takes the item's bus name, unless it holds it already, and registers it with the tray.
//
// Parameters:
//   - ctx: bounds the registration.
func (t *tray) show(ctx context.Context) {
	if !t.shown {
		_, err := bus.Own(ctx, t.conn, t.name)
		if err != nil {
			t.log.Warn().Err(err).Str("name", t.name).Msg("could not take the tray icon's name")

			return
		}

		t.shown = true
	}

	t.register(ctx)
}

// register registers the item with the tray. With no tray yet, the item waits for one.
//
// Parameters:
//   - ctx: bounds the call.
func (t *tray) register(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	err := t.conn.Object(watcherName, watcherPath).
		CallWithContext(ctx, watcherName+".RegisterStatusNotifierItem", 0, t.name).Err
	if err != nil {
		t.log.Debug().Err(err).Msg("no system tray to show the icon in yet")
	}
}

// hide gives the item's bus name back, which takes it out of the tray.
func (t *tray) hide() {
	if !t.shown {
		return
	}

	t.shown = false

	bus.Release(t.ctx, t.conn, t.name, t.log)
}

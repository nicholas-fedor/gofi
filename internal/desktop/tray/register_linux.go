// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/settings"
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
	err := conn.AddMatchSignalContext(ctx,
		dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, watcherName),
	)
	if err != nil {
		return nil, fmt.Errorf("watch the tray: %w", err)
	}

	owners := make(chan *dbus.Signal, signalBuffer)
	conn.Signal(owners)

	return owners, nil
}

// wanted reads desktop.tray.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//
// Returns:
//   - bool: whether the tray shows, as it does when the setting cannot be read.
func (t *tray) wanted(ctx context.Context, cfg SettingReader) bool {
	on, err := cfg.Bool(ctx, settings.TrayKey)
	if err != nil {
		t.log.Warn().Err(err).Msg("could not read whether the tray icon shows")

		return true
	}

	return on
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
		reply, err := t.conn.RequestName(t.name, dbus.NameFlagDoNotQueue)
		if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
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

// follow reads desktop.tray after a change of the settings, and shows or hides the item when it
// changed.
//
// Parameters:
//   - ctx: bounds the read and the registration.
//   - cfg: the settings.
//   - was: whether the item showed.
//
// Returns:
//   - bool: whether it shows now.
func (t *tray) follow(ctx context.Context, cfg SettingReader, was bool) bool {
	now := t.wanted(ctx, cfg)

	switch {
	case now == was:
	case now:
		t.show(ctx)
	default:
		t.hide()
	}

	return now
}

// hide gives the item's bus name back, which takes it out of the tray.
func (t *tray) hide() {
	if !t.shown {
		return
	}

	t.shown = false

	_, err := t.conn.ReleaseName(t.name)
	if err != nil {
		t.log.Debug().Err(err).Msg("could not give the tray icon's name back")
	}
}

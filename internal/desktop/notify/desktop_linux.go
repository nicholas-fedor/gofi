// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/build"
)

// desktop sends notifications to the org.freedesktop.Notifications service. Each notification
// replaces the one before it, so track changes do not pile up.
type desktop struct {
	// conn is the bus connection.
	conn *dbus.Conn
	// id is the ID of the notification shown last, or 0 for none.
	id uint32
}

// The notification service and its calls.
const (
	// service is the bus name of the notification service.
	service = "org.freedesktop.Notifications"
	// servicePath is the object path of the notification service.
	servicePath dbus.ObjectPath = "/org/freedesktop/Notifications"
	// appName names gofi to the service.
	appName = build.Name
	// bodyMarkup is the capability of a service that reads markup in the body.
	bodyMarkup = "body-markup"
	// serverDefault asks the service for its own expiry time.
	serverDefault int32 = -1
	// callTimeout bounds each call to the service.
	callTimeout = 5 * time.Second
)

var _ sender = (*desktop)(nil)

// newDesktop returns a sender on conn.
//
// Parameters:
//   - conn: the bus connection.
//
// Returns:
//   - *desktop: the sender.
func newDesktop(conn *dbus.Conn) *desktop {
	return &desktop{conn: conn, id: 0}
}

// send shows a notification. Markup characters in the body are escaped for a service that reads
// markup there.
//
// Parameters:
//   - ctx: bounds the calls.
//   - summary: the title line.
//   - body: the body, plain text.
//
// Returns:
//   - error: the call failure.
func (d *desktop) send(ctx context.Context, summary, body string) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	obj := d.conn.Object(service, servicePath)

	var caps []string

	err := obj.CallWithContext(ctx, service+".GetCapabilities", 0).Store(&caps)
	if err != nil {
		return fmt.Errorf("notification capabilities: %w", err)
	}

	if slices.Contains(caps, bodyMarkup) {
		body = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body)
	}

	var id uint32

	err = obj.CallWithContext(ctx, service+".Notify", 0,
		appName, d.id, "", summary, body, []string{}, map[string]dbus.Variant{}, serverDefault).Store(&id)
	if err != nil {
		return fmt.Errorf("notify: %w", err)
	}

	d.id = id

	return nil
}

// server returns the name and version of the notification service.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - string: the name and version, such as dunst 1.11.0.
//   - error: a failure wrapping [ErrNoService].
func (d *desktop) server(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	var name, vendor, version, spec string

	err := d.conn.Object(service, servicePath).CallWithContext(ctx, service+".GetServerInformation", 0).
		Store(&name, &vendor, &version, &spec)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoService, err)
	}

	return strings.TrimSpace(name + " " + version), nil
}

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
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
)

// desktop sends notifications to the org.freedesktop.Notifications service. Each notification
// replaces the one before it, so track changes do not pile up.
type desktop struct {
	// connect returns the bus connection, which is another one once the last one closed.
	connect func(ctx context.Context) (*dbus.Conn, error)
	// conn is the connection the service was last asked on, or nil before the first send.
	conn *dbus.Conn
	// caps are the service's capabilities, or nil before it answered on this connection and after a
	// notification failed.
	caps []string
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
	// appIcon is gofi's icon, by its name in the icon theme.
	appIcon = build.Name
	// hintDesktopEntry names gofi's desktop file to the service, without its .desktop suffix.
	hintDesktopEntry = "desktop-entry"
	// bodyMarkup is the capability of a service that reads markup in the body.
	bodyMarkup = "body-markup"
	// serverDefault asks the service for its own expiry time.
	serverDefault int32 = -1
	// callTimeout bounds each call to the service.
	callTimeout = 5 * time.Second
)

var _ sender = (*desktop)(nil)

// newDesktop returns a sender that has asked for no connection yet.
//
// Parameters:
//   - connect: returns the bus connection, such as [bus.Session.Conn].
//
// Returns:
//   - *desktop: the sender.
func newDesktop(connect func(ctx context.Context) (*dbus.Conn, error)) *desktop {
	return &desktop{connect: connect, conn: nil, caps: nil, id: 0}
}

// Probe reports whether the session bus and its notification service answer.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - string: the service's name and version, such as dunst 1.11.0.
//   - error: a failure wrapping [followers.ErrUnavailable] or [ErrNoService].
func Probe(ctx context.Context) (string, error) {
	conn, err := bus.Connect(ctx)
	if err != nil {
		return "", fmt.Errorf("probe notifications: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return serverName(ctx, conn)
}

// send shows a notification with gofi's icon and desktop file. Markup characters in the body are
// escaped for a service that reads markup there. The service's capabilities are asked at the first
// send on a connection, and again after a notification failed.
//
// Parameters:
//   - ctx: bounds the calls.
//   - summary: the title line.
//   - body: the body, plain text.
//
// Returns:
//   - error: a failure wrapping [followers.ErrUnavailable] or [ErrNoService] when the desktop has
//     nothing to show it, or the failure of a service that answers.
func (d *desktop) send(ctx context.Context, summary, body string) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	conn, err := d.connect(ctx)
	if err != nil {
		return fmt.Errorf("connect to the notification service: %w", err)
	}

	if conn != d.conn {
		d.conn, d.caps, d.id = conn, nil, 0
	}

	obj := conn.Object(service, servicePath)

	if d.caps == nil {
		var caps []string

		err = obj.CallWithContext(ctx, service+".GetCapabilities", 0).Store(&caps)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNoService, err)
		}

		d.caps = append([]string{}, caps...)
	}

	if slices.Contains(d.caps, bodyMarkup) {
		body = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body)
	}

	var id uint32

	hints := map[string]dbus.Variant{hintDesktopEntry: dbus.MakeVariant(build.Name)}

	err = obj.CallWithContext(ctx, service+".Notify", 0,
		appName, d.id, appIcon, summary, body, []string{}, hints, serverDefault).Store(&id)
	if err != nil {
		// Without capabilities, the next send finds out whether the service is gone.
		d.caps = nil

		return fmt.Errorf("notify: %w", err)
	}

	d.id = id

	return nil
}

// serverName returns the name and version of the notification service.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the bus connection.
//
// Returns:
//   - string: the name and version, such as dunst 1.11.0.
//   - error: a failure wrapping [ErrNoService].
func serverName(ctx context.Context, conn *dbus.Conn) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	var name, vendor, version, spec string

	err := conn.Object(service, servicePath).CallWithContext(ctx, service+".GetServerInformation", 0).
		Store(&name, &vendor, &version, &spec)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoService, err)
	}

	return strings.TrimSpace(name + " " + version), nil
}

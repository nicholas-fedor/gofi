// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package bus

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
	"github.com/godbus/dbus/v5"
)

// The session bus on Linux.
const (
	// Supported reports that Linux runs the session bus integrations. Those are the media controls,
	// the desktop's notifications, the tray icon, and the Plasma widget, with the systemd service
	// and the terminal that opens the TUI from the desktop.
	Supported = true
	// addressVar names the environment variable that holds the session bus address.
	addressVar = "DBUS_SESSION_BUS_ADDRESS"
)

// Connect opens a private connection to the session bus.
//
// It never starts a bus.
//
// Parameters:
//   - ctx: bounds the handshake. The connection is still open after the context ends, which lets
//     the caller release its names then. The caller closes the connection when done.
//
// Returns:
//   - *dbus.Conn: the connection, ready for calls.
//   - error: a failure wrapping [followers.ErrUnavailable].
func Connect(ctx context.Context) (*dbus.Conn, error) {
	address, err := locate(os.Getenv(addressVar), xdg.RuntimeDir)
	if err != nil {
		return nil, err
	}

	return dial(ctx, address)
}

// dial opens a private connection to the bus at address and says hello.
//
// Parameters:
//   - ctx: bounds the handshake. The connection is still open after the context ends.
//   - address: the bus address, such as unix:path=/run/user/1000/bus.
//
// Returns:
//   - *dbus.Conn: the connection, ready for calls.
//   - error: a failure wrapping [followers.ErrUnavailable].
func dial(ctx context.Context, address string) (*dbus.Conn, error) {
	conn, err := dbus.Dial(address)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreachable, err)
	}

	// Closing the connection ends a handshake that is still running when the context ends.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	err = conn.Auth(nil)
	if err == nil {
		err = conn.Hello()
	}

	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("%w: %w", errUnreachable, err)
	}

	return conn, nil
}

// locate finds the session bus at the address the environment names. Without one, it takes the bus
// socket in the runtime directory, where systemd and dbus-broker put it.
//
// Parameters:
//   - env: the value of DBUS_SESSION_BUS_ADDRESS, or "".
//   - runtimeDir: the XDG runtime directory.
//
// Returns:
//   - string: the bus address.
//   - error: a failure wrapping [followers.ErrUnavailable] when the environment gives no address
//     and the runtime directory has no bus socket.
func locate(env, runtimeDir string) (string, error) {
	if env != "" {
		return env, nil
	}

	socket := filepath.Join(runtimeDir, "bus")

	info, err := os.Stat(socket)
	if err != nil || info.Mode().Type() != os.ModeSocket {
		return "", errUnreachable
	}

	return "unix:path=" + dbus.EscapeBusAddressValue(socket), nil
}

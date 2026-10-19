// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
)

// The user's systemd manager on the session bus.
const (
	// managerName is the manager's bus name.
	managerName = "org.freedesktop.systemd1"
	// managerPath is the manager's object.
	managerPath = dbus.ObjectPath("/org/freedesktop/systemd1")
	// managerInterface is the manager's interface.
	managerInterface = "org.freedesktop.systemd1.Manager"
	// fileNotFound is the error the manager answers for a unit with no unit file.
	fileNotFound = "org.freedesktop.DBus.Error.FileNotFound"
	// replaceMode is the job mode that replaces a pending job of the unit.
	replaceMode = "replace"
)

// Installed reports whether gofi's user unit is installed, as task install installs it.
//
// Parameters:
//   - ctx: bounds the bus connection and the call.
//
// Returns:
//   - bool: whether the unit file is there.
//   - error: the bus or manager failure.
func (User) Installed(ctx context.Context) (bool, error) {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return false, fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return installed(ctx, conn)
}

// Start starts gofi's user unit. It returns once systemd has the job, before gofi serve answers.
//
// Parameters:
//   - ctx: bounds the bus connection and the call.
//
// Returns:
//   - error: the bus or manager failure.
func (User) Start(ctx context.Context) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return start(ctx, conn)
}

// installed asks the manager on conn for the state of gofi's unit file.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the session bus.
//
// Returns:
//   - bool: whether the unit file is there.
//   - error: the manager's failure, other than a missing file.
func installed(ctx context.Context, conn *dbus.Conn) (bool, error) {
	var state string

	err := conn.Object(managerName, managerPath).
		CallWithContext(ctx, managerInterface+".GetUnitFileState", 0, Unit).Store(&state)

	var busErr dbus.Error

	switch {
	case errors.As(err, &busErr) && busErr.Name == fileNotFound:
		return false, nil
	case err != nil:
		return false, fmt.Errorf("ask systemd for %s: %w", Unit, err)
	default:
		return true, nil
	}
}

// start asks the manager on conn to start gofi's unit.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the session bus.
//
// Returns:
//   - error: the manager's failure.
func start(ctx context.Context, conn *dbus.Conn) error {
	var job dbus.ObjectPath

	err := conn.Object(managerName, managerPath).
		CallWithContext(ctx, managerInterface+".StartUnit", 0, Unit, replaceMode).Store(&job)
	if err != nil {
		return fmt.Errorf("start %s: %w", Unit, err)
	}

	return nil
}

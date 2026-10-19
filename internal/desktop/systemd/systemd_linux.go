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
	// enabledState is the unit file state of a unit enabled to start with its target.
	enabledState = "enabled"
	// failMode is the job mode that fails when a job of the unit is pending.
	failMode = "fail"
	// collectMode makes a transient unit go once it ends, failed or not.
	collectMode = "inactive-or-failed"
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

// Enabled reports whether gofi's user unit starts with the desktop session.
//
// Parameters:
//   - ctx: bounds the bus connection and the call.
//
// Returns:
//   - bool: whether the unit file is enabled.
//   - error: the bus or manager failure, such as a unit that is not installed.
func (User) Enabled(ctx context.Context) (bool, error) {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return false, fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	state, err := unitFileState(ctx, conn)

	return state == enabledState, err
}

// Enable makes gofi's user unit start with the desktop session, as systemctl --user enable does.
//
// Parameters:
//   - ctx: bounds the bus connection and the calls.
//
// Returns:
//   - error: the bus or manager failure.
func (User) Enable(ctx context.Context) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return enable(ctx, conn)
}

// Disable stops gofi's user unit starting with the desktop session, as systemctl --user disable
// does. A running gofi serve keeps running.
//
// Parameters:
//   - ctx: bounds the bus connection and the calls.
//
// Returns:
//   - error: the bus or manager failure.
func (User) Disable(ctx context.Context) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return disable(ctx, conn)
}

// disable asks the manager on conn to disable gofi's unit file and reload.
//
// Parameters:
//   - ctx: bounds the calls.
//   - conn: the session bus.
//
// Returns:
//   - error: the manager's failure.
func disable(ctx context.Context, conn *dbus.Conn) error {
	var changes []unitChange

	err := conn.Object(managerName, managerPath).
		CallWithContext(ctx, managerInterface+".DisableUnitFiles", 0, []string{Unit}, false).Store(&changes)
	if err != nil {
		return fmt.Errorf("disable %s: %w", Unit, err)
	}

	return reload(ctx, conn)
}

// enable asks the manager on conn to enable gofi's unit file and reload.
//
// Parameters:
//   - ctx: bounds the calls.
//   - conn: the session bus.
//
// Returns:
//   - error: the manager's failure.
func enable(ctx context.Context, conn *dbus.Conn) error {
	var (
		installInfo bool
		changes     []unitChange
	)

	err := conn.Object(managerName, managerPath).
		CallWithContext(ctx, managerInterface+".EnableUnitFiles", 0, []string{Unit}, false, true).
		Store(&installInfo, &changes)
	if err != nil {
		return fmt.Errorf("enable %s: %w", Unit, err)
	}

	return reload(ctx, conn)
}

// StartTransient runs argv as a transient user unit called name, as systemd-run --user does.
// The program runs in a unit of its own, with the user manager's environment, so it outlives
// gofi, and the unit goes once the program ends.
//
// Parameters:
//   - ctx: bounds the bus connection and the call.
//   - name: the unit's name, such as app-gofi-1.service.
//   - description: what the unit runs, as systemctl shows it.
//   - argv: the command line, its first word an absolute path.
//
// Returns:
//   - error: the bus or manager failure.
func (User) StartTransient(ctx context.Context, name, description string, argv []string) error {
	conn, err := sessionbus.Connect(ctx)
	if err != nil {
		return fmt.Errorf("reach systemd: %w", err)
	}

	defer func() { _ = conn.Close() }()

	return startTransient(ctx, conn, name, description, argv)
}

// startTransient asks the manager on conn to run argv as the transient unit name.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the session bus.
//   - name: the unit's name.
//   - description: what the unit runs.
//   - argv: the command line, its first word an absolute path.
//
// Returns:
//   - error: the manager's failure.
func startTransient(ctx context.Context, conn *dbus.Conn, name, description string, argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("start %s: %w", name, ErrNoCommand)
	}

	properties := []unitProperty{
		{Name: "Description", Value: dbus.MakeVariant(description)},
		{Name: "ExecStart", Value: dbus.MakeVariant([]execCommand{{Path: argv[0], Argv: argv, IgnoreFailure: false}})},
		{Name: "CollectMode", Value: dbus.MakeVariant(collectMode)},
	}

	var job dbus.ObjectPath

	err := conn.Object(managerName, managerPath).CallWithContext(
		ctx, managerInterface+".StartTransientUnit", 0, name, failMode, properties, []auxUnit{},
	).Store(&job)
	if err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}

	return nil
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
	_, err := unitFileState(ctx, conn)

	var busErr dbus.Error

	switch {
	case errors.As(err, &busErr) && busErr.Name == fileNotFound:
		return false, nil
	case err != nil:
		return false, err
	default:
		return true, nil
	}
}

// reload asks the manager on conn to read the unit files again.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the session bus.
//
// Returns:
//   - error: the manager's failure.
func reload(ctx context.Context, conn *dbus.Conn) error {
	err := conn.Object(managerName, managerPath).CallWithContext(ctx, managerInterface+".Reload", 0).Err
	if err != nil {
		return fmt.Errorf("reload systemd: %w", err)
	}

	return nil
}

// unitFileState asks the manager on conn for the state of gofi's unit file, such as enabled.
//
// Parameters:
//   - ctx: bounds the call.
//   - conn: the session bus.
//
// Returns:
//   - string: the state.
//   - error: the manager's failure, such as a dbus.Error for a missing file.
func unitFileState(ctx context.Context, conn *dbus.Conn) (string, error) {
	var state string

	err := conn.Object(managerName, managerPath).
		CallWithContext(ctx, managerInterface+".GetUnitFileState", 0, Unit).Store(&state)
	if err != nil {
		return "", fmt.Errorf("ask systemd for %s: %w", Unit, err)
	}

	return state, nil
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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// fakeManager plays the user's systemd manager. It knows gofi's unit file or not, enabled or not,
// and records what it is asked to do.
type fakeManager struct {
	// calls are the calls made of it, such as StartUnit gofi.service replace.
	calls []string
	// mu guards calls and enabled.
	mu sync.Mutex
	// installed reports whether the unit file is there.
	installed bool
	// enabled reports whether the unit file is enabled.
	enabled bool
}

// wireProperty is a transient unit's property in the "(sv)" signature of systemd's
// StartTransientUnit. With it the fake refuses properties in another order.
type wireProperty struct {
	// Name is the property's name.
	Name string
	// Value is the property's value.
	Value dbus.Variant
}

// wireAux is an auxiliary unit in the "(sa(sv))" signature.
type wireAux struct {
	// Name is the unit's name.
	Name string
	// Properties are what the unit is set up with.
	Properties []wireProperty
}

// errNoBus is the failure of a session without a bus.
var errNoBus = errors.New("no session bus")

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// GetUnitFileState answers enabled or disabled for an installed unit, and a missing file otherwise.
//
// Returns:
//   - string: the unit's state.
//   - *dbus.Error: that the unit has no file.
func (f *fakeManager) GetUnitFileState(string) (string, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch {
	case !f.installed:
		return "", dbus.NewError(fileNotFound, []any{"No such file or directory"})
	case f.enabled:
		return enabledState, nil
	default:
		return "disabled", nil
	}
}

// StartUnit records the unit and the mode, and returns a job.
//
// Parameters:
//   - name: the unit's name.
//   - mode: the job mode.
//
// Returns:
//   - dbus.ObjectPath: the job.
//   - *dbus.Error: always nil.
func (f *fakeManager) StartUnit(name, mode string) (dbus.ObjectPath, *dbus.Error) {
	f.record("StartUnit " + name + " " + mode)

	return "/org/freedesktop/systemd1/job/1", nil
}

// EnableUnitFiles enables the unit and records the call.
//
// Parameters:
//   - files: the unit files.
//   - runtime: whether the change lasts only until the next boot.
//   - force: whether to replace files in the way.
//
// Returns:
//   - bool: always true, for a unit with install information.
//   - []unitChange: the link made.
//   - *dbus.Error: always nil.
func (f *fakeManager) EnableUnitFiles(files []string, runtime, force bool) (bool, []unitChange, *dbus.Error) {
	f.mu.Lock()
	f.enabled = true
	f.mu.Unlock()

	f.record(fmt.Sprintf("EnableUnitFiles %v %t %t", files, runtime, force))

	return true, []unitChange{{Kind: "symlink", File: "/wants/" + unit, Target: "/" + unit}}, nil
}

// DisableUnitFiles disables the unit and records the call.
//
// Parameters:
//   - files: the unit files.
//   - runtime: whether the change is only for this boot.
//
// Returns:
//   - []unitChange: the link removed.
//   - *dbus.Error: always nil.
func (f *fakeManager) DisableUnitFiles(files []string, runtime bool) ([]unitChange, *dbus.Error) {
	f.mu.Lock()
	f.enabled = false
	f.mu.Unlock()

	f.record(fmt.Sprintf("DisableUnitFiles %v %t", files, runtime))

	return []unitChange{{Kind: "unlink", File: "/wants/" + unit, Target: ""}}, nil
}

// StartTransientUnit records the unit's name, its command, and its other properties.
//
// Parameters:
//   - name: the unit's name.
//   - mode: the job mode.
//   - properties: the unit's properties, one of which is its command.
//
// Returns:
//   - dbus.ObjectPath: the job.
//   - *dbus.Error: always nil.
func (f *fakeManager) StartTransientUnit(
	name, mode string, properties []wireProperty, _ []wireAux,
) (dbus.ObjectPath, *dbus.Error) {
	call := "StartTransientUnit " + name + " " + mode

	var callSb89 strings.Builder
	for _, property := range properties {
		if property.Name == "ExecStart" {
			var commands []execCommand

			if err := property.Value.Store(&commands); err != nil || len(commands) != 1 {
				return "", dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", nil)
			}

			fmt.Fprintf(&callSb89, " %s %v", commands[0].Path, commands[0].Argv)

			continue
		}

		fmt.Fprintf(&callSb89, " %s=%v", property.Name, property.Value.Value())
	}
	call += callSb89.String()

	f.record(call)

	return "/org/freedesktop/systemd1/job/2", nil
}

// Reload records the call.
//
// Returns:
//   - *dbus.Error: always nil.
func (f *fakeManager) Reload() *dbus.Error {
	f.record("Reload")

	return nil
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *fakeManager) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// made returns the calls made of the fake.
//
// Returns:
//   - []string: a copy of the calls, in order.
func (f *fakeManager) made() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// runManager starts a private bus with fake on it as the systemd manager and returns the bus
// address.
//
// Parameters:
//   - t: the test.
//   - fake: the fake manager.
//
// Returns:
//   - string: the address.
func runManager(t *testing.T, fake *fakeManager) string {
	t.Helper()

	address := bustest.Start(t)
	conn := bustest.Dial(t, address)

	require.NoError(t, conn.Export(fake, managerPath, managerInterface))

	reply, err := conn.RequestName(managerName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)

	return address
}

// TestInstalled covers the unit file being there or not, and a bus with no systemd manager.
func TestInstalled(t *testing.T) {
	t.Parallel()

	for _, want := range []bool{true, false} {
		conn := bustest.Dial(t, runManager(t, &fakeManager{calls: nil, mu: sync.Mutex{}, installed: want, enabled: false}))

		got, err := installed(t.Context(), conn)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}

	_, err := installed(t.Context(), bustest.Dial(t, bustest.Start(t)))
	require.Error(t, err)
}

// TestStart covers starting the unit, which replaces a pending job, and a bus with no systemd
// manager.
func TestStart(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	conn := bustest.Dial(t, runManager(t, fake))

	require.NoError(t, start(t.Context(), conn))
	assert.Equal(t, []string{"StartUnit gofi.service replace"}, fake.made())

	require.Error(t, start(t.Context(), bustest.Dial(t, bustest.Start(t))))
}

// TestEnable covers:
//   - enabling and disabling the unit, each followed by a reload.
//   - the enabled state either way.
//   - a bus with no systemd manager.
func TestEnable(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	conn := bustest.Dial(t, runManager(t, fake))

	require.NoError(t, enable(t.Context(), conn))

	state, err := unitFileState(t.Context(), conn)
	require.NoError(t, err)
	assert.Equal(t, enabledState, state)

	require.NoError(t, disable(t.Context(), conn))
	assert.Equal(t, []string{
		"EnableUnitFiles [gofi.service] false true", "Reload", "DisableUnitFiles [gofi.service] false", "Reload",
	}, fake.made())

	empty := bustest.Dial(t, bustest.Start(t))
	require.Error(t, enable(t.Context(), empty))
	require.Error(t, disable(t.Context(), empty))
	require.Error(t, reload(t.Context(), empty))
}

// TestStartTransient covers running a command as a transient unit that goes once it ends, and a
// command with nothing to run.
func TestStartTransient(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	conn := bustest.Dial(t, runManager(t, fake))

	err := startTransient(t.Context(), conn, "app-gofi-1.service", "gofi", []string{"/usr/bin/konsole", "-e", "gofi"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"StartTransientUnit app-gofi-1.service fail Description=gofi /usr/bin/konsole [/usr/bin/konsole -e gofi] " +
			"CollectMode=inactive-or-failed",
	}, fake.made())

	require.ErrorIs(t, startTransient(t.Context(), conn, "app-gofi-2.service", "gofi", nil), errNoCommand)
	require.Error(t, startTransient(
		t.Context(), bustest.Dial(t, bustest.Start(t)), "app-gofi-3.service", "gofi", []string{"/bin/true"},
	))
}

// TestUser covers the user service on a shared session whose every call goes over the one
// connection it dials.
func TestUser(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{calls: nil, mu: sync.Mutex{}, installed: true, enabled: false}
	address := runManager(t, fake)
	dials := 0

	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) {
		dials++

		return dbus.Connect(address)
	})
	t.Cleanup(func() { _ = session.Close() })

	user := NewUser(session)

	got, err := user.Installed(t.Context())
	require.NoError(t, err)
	assert.True(t, got)
	require.NoError(t, user.Start(t.Context()))

	require.NoError(t, user.Enable(t.Context()))

	on, err := user.Enabled(t.Context())
	require.NoError(t, err)
	assert.True(t, on)

	require.NoError(t, user.Disable(t.Context()))
	require.NoError(t, user.StartTransient(t.Context(), "app-gofi-1.service", "gofi", []string{"/bin/true"}))

	on, err = user.Enabled(t.Context())
	require.NoError(t, err)
	assert.False(t, on)
	assert.Equal(t, 1, dials, "every call shares one connection")

	none := NewUser(bus.NewSession(func(context.Context) (*dbus.Conn, error) { return nil, errNoBus }))

	_, err = none.Installed(t.Context())
	require.ErrorIs(t, err, errNoBus)
	require.ErrorIs(t, none.Start(t.Context()), errNoBus)
	require.ErrorIs(t, none.Enable(t.Context()), errNoBus)
	require.ErrorIs(t, none.Disable(t.Context()), errNoBus)
	require.ErrorIs(t, none.StartTransient(t.Context(), "app-gofi-2.service", "gofi", []string{"/bin/true"}),
		errNoBus)

	_, err = none.Enabled(t.Context())
	require.ErrorIs(t, err, errNoBus)
}

// TestWireSignatures covers the D-Bus signatures of the manager's structs, which godbus builds from
// the order of their fields. A reordered field fails here.
func TestWireSignatures(t *testing.T) {
	t.Parallel()

	for want, value := range map[string]any{
		"(sss)":    unitChange{},
		"(sv)":     unitProperty{},
		"(sa(sv))": auxUnit{},
		"(sasb)":   execCommand{},
	} {
		assert.Equal(t, want, dbus.SignatureOf(value).String())
	}
}

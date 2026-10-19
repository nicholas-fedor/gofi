// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package systemd

import (
	"os"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus/sessionbustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// fakeManager plays the user's systemd manager: it knows gofi's unit file or not, and records
// the units it is asked to start.
type fakeManager struct {
	// started are the units and job modes StartUnit was asked for.
	started []string
	// mu guards started.
	mu sync.Mutex
	// installed reports whether the unit file is there.
	installed bool
}

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// GetUnitFileState answers disabled for an installed unit, and a missing file otherwise.
func (f *fakeManager) GetUnitFileState(string) (string, *dbus.Error) {
	if !f.installed {
		return "", dbus.NewError(fileNotFound, []any{"No such file or directory"})
	}

	return "disabled", nil
}

// StartUnit records the unit and the mode, and answers a job.
func (f *fakeManager) StartUnit(name, mode string) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.started = append(f.started, name+" "+mode)

	return "/org/freedesktop/systemd1/job/1", nil
}

// starts returns the units and job modes StartUnit was asked for.
func (f *fakeManager) starts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.started...)
}

// runManager starts a private bus with fake on it as the systemd manager and returns the bus
// address.
func runManager(t *testing.T, fake *fakeManager) string {
	t.Helper()

	address := sessionbustest.Start(t)
	conn := sessionbustest.Dial(t, address)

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
		conn := sessionbustest.Dial(t, runManager(t, &fakeManager{started: nil, mu: sync.Mutex{}, installed: want}))

		got, err := installed(t.Context(), conn)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}

	_, err := installed(t.Context(), sessionbustest.Dial(t, sessionbustest.Start(t)))
	require.Error(t, err)
}

// TestStart covers starting the unit, which replaces a pending job, and a bus with no systemd
// manager.
func TestStart(t *testing.T) {
	t.Parallel()

	fake := &fakeManager{started: nil, mu: sync.Mutex{}, installed: true}
	conn := sessionbustest.Dial(t, runManager(t, fake))

	require.NoError(t, start(t.Context(), conn))
	assert.Equal(t, []string{"gofi.service replace"}, fake.starts())

	require.Error(t, start(t.Context(), sessionbustest.Dial(t, sessionbustest.Start(t))))
}

// TestUser covers the user service on the bus the environment names, and no reachable bus.
func TestUser(t *testing.T) {
	fake := &fakeManager{started: nil, mu: sync.Mutex{}, installed: true}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", runManager(t, fake))

	got, err := User{}.Installed(t.Context())
	require.NoError(t, err)
	assert.True(t, got)
	require.NoError(t, User{}.Start(t.Context()))
	assert.Len(t, fake.starts(), 1)

	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/bus")

	_, err = User{}.Installed(t.Context())
	require.Error(t, err)
	require.Error(t, User{}.Start(t.Context()))
}

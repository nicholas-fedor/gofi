// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus/bustest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestRun covers notifications on the shared session connection:
//   - the snapshot at startup shows nothing.
//   - the next track shows.
//   - Run returns when the subscription closes, and leaves the connection open.
func TestRun(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	session := bus.NewSession(func(ctx context.Context) (*dbus.Conn, error) { return bus.Dial(ctx, address) })
	t.Cleanup(func() { _ = session.Close() })

	svc := startService(t, address)
	states := make(chan playback.State, 1)
	done := make(chan error, 1)
	notifier := New(session, notificationsOn(t), nopLog())

	go func() { done <- notifier.Run(t.Context(), states) }()

	states <- *queue(playback.StatusPlaying, 1)
	states <- *queue(playback.StatusPlaying, 2)

	assert.Equal(t, "Track 2 · Artist", svc.next(t).summary)

	close(states)

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "Run did not return")
	}

	conn, err := session.Conn(t.Context())
	require.NoError(t, err)
	assert.True(t, conn.Connected(), "the shared connection stays open")
}

// TestRunWithoutBus covers a session without a bus, which Run reports as unreachable so that
// gofi runs on without notifications.
func TestRunWithoutBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	err := New(bus.NewSession(bus.Connect), mocks.NewMockReader(t), nopLog()).Run(t.Context(), make(chan playback.State))
	require.ErrorIs(t, err, bus.ErrUnreachable)
	require.ErrorIs(t, err, followers.ErrUnavailable)
}

// TestProbe covers the doctor's check:
//   - a bus with a notification service names it.
//   - a bus without one says so.
//   - a session without a bus says that.
func TestProbe(t *testing.T) {
	address := bustest.Start(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)

	_, err := Probe(t.Context())
	require.ErrorIs(t, err, ErrNoService)

	startService(t, address)

	name, err := Probe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "fake 1.0", name)

	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	_, err = Probe(t.Context())
	require.ErrorIs(t, err, bus.ErrUnreachable)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestRun covers notifications on the shared session connection:
//   - the snapshot at startup shows nothing.
//   - the next track shows.
//   - Run returns when the subscription closes, and leaves the connection open.
func TestRun(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) { return dbus.Connect(address) })
	t.Cleanup(func() { _ = session.Close() })

	svc := startService(t, address)
	states := make(chan playback.State, 1)
	done := make(chan error, 1)
	notifier := New(session, func(string, string) { t.Error("the desktop shows it") }, notificationsOn(t), nopLog())

	go func() { done <- notifier.Run(t.Context(), states) }()

	states <- *snapshot(playback.StatusPlaying, 1)
	states <- *snapshot(playback.StatusPlaying, 2)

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

// TestFallbackServiceStarts covers a notification service that starts after gofi. The terminal shows
// the tracks before, and the desktop shows the ones after.
func TestFallbackServiceStarts(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) { return dbus.Connect(address) })
	t.Cleanup(func() { _ = session.Close() })

	terminal := make(chan string, 1)
	out := &fallback{
		desktop: newDesktop(session.Conn), terminal: func(summary, _ string) { terminal <- summary }, log: nopLog(),
		logged: false,
	}

	require.NoError(t, out.send(t.Context(), "Track 1", ""))
	assert.Equal(t, "Track 1", <-terminal, "nothing is on the bus yet")

	svc := startService(t, address)

	require.NoError(t, out.send(t.Context(), "Track 2", ""))
	assert.Equal(t, "Track 2", svc.next(t).summary)
	assert.Empty(t, terminal)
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
	require.ErrorIs(t, err, followers.ErrUnavailable)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestDesktopSend covers the Notify call:
//   - gofi's name, icon, and desktop file.
//   - no actions.
//   - the capabilities asked once for the connection.
//   - the service's own expiry.
//   - each notification replacing the one before it.
func TestDesktopSend(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	svc := startService(t, address)
	out := newDesktop(dialed(bustest.Dial(t, address)))

	require.NoError(t, out.send(t.Context(), "Track 1 · Artist", "Album · 2001"))
	assert.Equal(t, notification{
		hints: map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant("gofi")}, app: "gofi", icon: "gofi",
		summary: "Track 1 · Artist", body: "Album · 2001", actions: []string{}, replaces: 0, timeout: -1,
	}, svc.next(t))

	require.NoError(t, out.send(t.Context(), "Track 2 · Artist", ""))
	assert.Equal(t, uint32(1), svc.next(t).replaces, "the second notification replaces the first")
	assert.Equal(t, int32(1), svc.asked.Load(), "the capabilities are asked once for the connection")
}

// TestDesktopMarkup covers the body of a service that reads markup, whose markup characters are
// escaped, and of one that does not, which is sent as it is. The summary is never markup.
func TestDesktopMarkup(t *testing.T) {
	t.Parallel()

	// tests lists each service's capabilities with the body it receives.
	tests := []struct {
		name string
		want string
		caps []string
	}{
		{name: "markup", caps: []string{"body", bodyMarkup}, want: "Rock &amp; Roll &lt;Live&gt; · 1999"},
		{name: "plain", caps: []string{"body"}, want: "Rock & Roll <Live> · 1999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			address := bustest.Start(t)
			svc := startService(t, address, tt.caps...)
			out := newDesktop(dialed(bustest.Dial(t, address)))

			require.NoError(t, out.send(t.Context(), "Ain't <It> & Fun", "Rock & Roll <Live> · 1999"))

			got := svc.next(t)
			assert.Equal(t, tt.want, got.body)
			assert.Equal(t, "Ain't <It> & Fun", got.summary)
		})
	}
}

// TestDesktopFailures covers the failures of a send:
//   - a bus with no notification service.
//   - a service that refuses, which is asked for its capabilities again at the next send.
//   - no bus.
func TestDesktopFailures(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	conn := bustest.Dial(t, address)
	out := newDesktop(dialed(conn))

	require.ErrorIs(t, out.send(t.Context(), "Track 1", ""), ErrNoService)

	_, err := serverName(t.Context(), conn)
	require.ErrorIs(t, err, ErrNoService)

	svc := startService(t, address)
	svc.setRefuse(true)

	err = out.send(t.Context(), "Track 1", "")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoService, "the service answers")

	svc.setRefuse(false)
	require.NoError(t, out.send(t.Context(), "Track 1", ""))
	assert.Equal(t, int32(2), svc.asked.Load())

	out.connect = func(context.Context) (*dbus.Conn, error) { return nil, followers.ErrUnavailable }

	require.ErrorIs(t, out.send(t.Context(), "Track 1", ""), followers.ErrUnavailable)
}

// TestDesktopReconnect covers a bus connection that closed. On the new one, the sender gets the
// service's capabilities again and replaces no notification of the old one.
func TestDesktopReconnect(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	svc := startService(t, address)
	out := newDesktop(dialed(bustest.Dial(t, address)))

	require.NoError(t, out.send(t.Context(), "Track 1", ""))
	svc.next(t)

	out.connect = dialed(bustest.Dial(t, address))

	require.NoError(t, out.send(t.Context(), "Track 2", ""))
	assert.Zero(t, svc.next(t).replaces)
	assert.Equal(t, int32(2), svc.asked.Load())
}

// TestDesktopServer covers the service's name and version.
func TestDesktopServer(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	startService(t, address)

	name, err := serverName(t.Context(), bustest.Dial(t, address))
	require.NoError(t, err)
	assert.Equal(t, "fake 1.0", name)
}

// dialed returns a connect that gives an open connection.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - func(context.Context) (*dbus.Conn, error): the connect.
func dialed(conn *dbus.Conn) func(context.Context) (*dbus.Conn, error) {
	return func(context.Context) (*dbus.Conn, error) { return conn, nil }
}

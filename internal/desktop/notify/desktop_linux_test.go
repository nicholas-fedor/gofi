// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus/bustest"
)

// TestDesktopSend covers the Notify call:
//   - gofi's name, icon and desktop file.
//   - no actions.
//   - the capabilities asked once for the connection.
//   - the service's own expiry.
//   - each notification replacing the one before it.
func TestDesktopSend(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	svc := startService(t, address)
	out := newDesktop(bustest.Dial(t, address))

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
// escaped. It also covers the body of one that does not, which is sent as it is. The summary is
// never markup.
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
			out := newDesktop(bustest.Dial(t, address))

			require.NoError(t, out.send(t.Context(), "Ain't <It> & Fun", "Rock & Roll <Live> · 1999"))

			got := svc.next(t)
			assert.Equal(t, tt.want, got.body)
			assert.Equal(t, "Ain't <It> & Fun", got.summary)
		})
	}
}

// TestDesktopFailures covers a bus with no notification service, and a service that refuses.
func TestDesktopFailures(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	out := newDesktop(bustest.Dial(t, address))

	require.Error(t, out.send(t.Context(), "Track 1", ""))

	_, err := out.server(t.Context())
	require.ErrorIs(t, err, ErrNoService)

	svc := startService(t, address)
	svc.setRefuse(true)

	require.Error(t, out.send(t.Context(), "Track 1", ""))
}

// TestDesktopServer covers the service's name and version.
func TestDesktopServer(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	startService(t, address)

	name, err := newDesktop(bustest.Dial(t, address)).server(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "fake 1.0", name)
}

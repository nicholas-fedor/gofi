// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"
	"os"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/settings/mocks"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNotifierName covers the name the log gives the notifications.
func TestNotifierName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "notifications", New(nil, nil, mocks.NewMockReader(t), nopLog()).Name())
}

// TestRunWithoutBus covers a system without a session bus, such as macOS, where the terminal shows
// each new track.
func TestRunWithoutBus(t *testing.T) {
	t.Parallel()

	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) { return nil, followers.ErrUnavailable })

	var shown []sent

	terminal := func(summary, body string) { shown = append(shown, sent{summary: summary, body: body}) }
	states := make(chan playback.State, 2)

	states <- *snapshot(playback.StatusPlaying, 1)
	states <- *snapshot(playback.StatusPlaying, 2)
	close(states)

	require.NoError(t, New(session, terminal, notificationsOn(t), nopLog()).Run(t.Context(), states))
	assert.Equal(t, []sent{{summary: "Track 2 · Artist", body: "Album · 2001"}}, shown)
}

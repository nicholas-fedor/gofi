// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tray

import (
	"runtime"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/tray/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestIcon covers the tray's name in the log. It also covers a session without a bus. That
// marks the tray unavailable on Linux. On the other systems, it ends the tray at once with
// nothing to report.
func TestIcon(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	log := zerolog.Nop()
	session := bus.NewSession(bus.Connect)
	icon := New(session, mocks.NewMockController(t), mocks.NewMockApp(t), &log)

	assert.Equal(t, "tray icon", icon.Name())

	err := icon.Run(t.Context(), make(chan playback.State))
	if runtime.GOOS != "linux" {
		require.NoError(t, err)

		return
	}

	require.ErrorIs(t, err, followers.ErrUnavailable)
}

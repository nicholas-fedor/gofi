// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"runtime"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/widget/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
)

// TestObject covers the widget's name in the log, and a session without a bus, which marks the
// widget unavailable on Linux and ends it at once with nothing to report on the other systems.
func TestObject(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	log := zerolog.Nop()
	obj := New(mocks.NewMockController(t), nil, nil, &log)

	assert.Equal(t, "Plasma widget", obj.Name())

	err := obj.Run(t.Context(), make(chan playback.State))
	if runtime.GOOS != "linux" {
		require.NoError(t, err)

		return
	}

	require.ErrorIs(t, err, followers.ErrUnavailable)
}

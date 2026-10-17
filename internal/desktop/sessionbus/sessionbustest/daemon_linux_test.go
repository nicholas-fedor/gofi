// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package sessionbustest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStart covers a private bus: clients connect to it, and it can start no services, so a
// call to a name nobody owns fails instead of starting the desktop's own service.
func TestStart(t *testing.T) {
	t.Parallel()

	address := Start(t)
	require.Contains(t, address, "unix:path=")

	conn := Dial(t, address)

	var activatable []string
	require.NoError(t, conn.BusObject().CallWithContext(t.Context(),
		"org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable))
	assert.Equal(t, []string{"org.freedesktop.DBus"}, activatable)

	err := conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").
		CallWithContext(t.Context(), "org.freedesktop.Notifications.GetCapabilities", 0).Err
	require.Error(t, err, "nothing owns the name, and nothing may start")
}

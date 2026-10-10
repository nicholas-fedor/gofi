// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

// TestMain points HOME and the XDG runtime directory at a fresh temporary directory and clears
// the bus address, so that no test reaches the desktop's own session bus or shows a real
// notification. The directory is removed once the tests finish.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-notify-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	_ = os.Setenv("HOME", home)
	_ = os.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	_ = os.Unsetenv("DBUS_SESSION_BUS_ADDRESS")

	xdg.Reload()

	code := m.Run()

	_ = os.RemoveAll(home)

	os.Exit(code)
}

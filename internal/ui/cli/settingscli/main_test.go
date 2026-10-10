// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingscli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

// TestMain points HOME and the XDG base directories at a fresh temporary directory, so nothing
// the tests resolve through gofi's directories or a session reaches the real home directory. The
// music folder it names does not exist. The directory is removed once the tests finish.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-settingscli-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for key, dir := range map[string]string{
		"HOME":            home,
		"XDG_DATA_HOME":   filepath.Join(home, "data"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_CACHE_HOME":  filepath.Join(home, "cache"),
		"XDG_STATE_HOME":  filepath.Join(home, "state"),
		"XDG_RUNTIME_DIR": filepath.Join(home, "run"),
		"XDG_MUSIC_DIR":   filepath.Join(home, "Music"),
	} {
		_ = os.Setenv(key, dir)
	}

	xdg.Reload()

	code := m.Run()

	_ = os.RemoveAll(home)

	os.Exit(code)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

// configHome is the XDG config directory the tests use, under which the themes directory is.
var configHome string

// TestMain points HOME and the XDG base directories at a fresh temporary directory, so nothing
// the tests resolve through gofi's directories reaches the real home directory. The directory
// is removed once the tests finish.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-cmd-theme-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	configHome = filepath.Join(home, "config")

	for key, dir := range map[string]string{
		"HOME":            home,
		"XDG_DATA_HOME":   filepath.Join(home, "data"),
		"XDG_CONFIG_HOME": configHome,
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

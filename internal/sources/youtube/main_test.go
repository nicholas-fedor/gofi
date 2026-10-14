// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

// TestMain runs the test binary as the fake yt-dlp when a test starts it as one, through the
// command factory fakeCommand builds, and runs the tests otherwise. No test runs the real
// yt-dlp or reaches YouTube. The tests run with HOME, the XDG base directories and the Windows
// application data folders pointed at a fresh temporary directory, so a source that resolves a
// browser profile never reads the real home directory. The directory is removed once the tests
// finish.
func TestMain(m *testing.M) {
	if config := os.Getenv(fakeEnv); config != "" {
		os.Exit(runFake(config, os.Getenv(fakeAsEnv), os.Args[1:]))
	}

	home, err := os.MkdirTemp("", "gofi-youtube-")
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
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
	} {
		_ = os.Setenv(key, dir)
	}

	xdg.Reload()

	code := m.Run()

	_ = os.RemoveAll(home)

	os.Exit(code)
}

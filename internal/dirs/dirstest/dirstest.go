// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirstest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
)

// Runner runs a package's tests and returns their exit code.
type Runner interface {
	// Run runs the tests.
	//
	// Returns:
	//   - int: the exit code for os.Exit.
	Run() int
}

// homePattern names the temporary home directory the tests run in.
const homePattern = "gofi-test-"

// busAddress is the variable with the address of the desktop's session bus.
const busAddress = "DBUS_SESSION_BUS_ADDRESS"

// RunIsolated runs the tests with the home directory, the XDG base directories, the music folder, and
// the Windows application data folders pointed at a fresh temporary directory.
//
// It also clears the session bus address, to run the tests away from the real home directory and
// the desktop's bus. The directories the variables point at do not exist until a test makes them.
//
// Parameters:
//   - tests: the package's tests, the [testing.M] of its TestMain.
//
// Returns:
//   - int: the tests' exit code, or 1 when the temporary directory cannot be made.
func RunIsolated(tests Runner) int {
	home, err := os.MkdirTemp("", homePattern)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	defer func() { _ = os.RemoveAll(home) }()

	isolate(home)

	return tests.Run()
}

// AssertMode checks a file's permission bits. It checks nothing on Windows, where a file has none
// and takes the access list of its folder.
//
// Parameters:
//   - t: the test.
//   - want: the permission bits.
//   - info: the file's information.
//   - note: what a failure says, as for [assert.Equal].
func AssertMode(t *testing.T, want fs.FileMode, info fs.FileInfo, note ...any) {
	t.Helper()

	if runtime.GOOS == "windows" {
		return
	}

	assert.Equal(t, want, info.Mode().Perm(), note...)
}

// isolate points the home directory and every directory gofi resolves at home. It clears the session bus
// address and makes xdg read the new variables.
//
// Parameters:
//   - home: the directory used as the home directory.
func isolate(home string) {
	for key, dir := range variables(home) {
		_ = os.Setenv(key, dir)
	}

	_ = os.Unsetenv(busAddress)

	xdg.Reload()

	// xdg asks Windows for the home directory, which no variable changes.
	xdg.Home = home
}

// variables returns the directory variables isolate sets, each under home.
//
// Parameters:
//   - home: the directory used as the home directory.
//
// Returns:
//   - map[string]string: each variable's value.
func variables(home string) map[string]string {
	return map[string]string{
		"HOME":            home,
		"USERPROFILE":     home,
		"XDG_DATA_HOME":   filepath.Join(home, "data"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_CACHE_HOME":  filepath.Join(home, "cache"),
		"XDG_STATE_HOME":  filepath.Join(home, "state"),
		"XDG_RUNTIME_DIR": filepath.Join(home, "run"),
		"XDG_MUSIC_DIR":   filepath.Join(home, "Music"),
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
	}
}

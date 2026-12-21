// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirstest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest/mocks"
)

// TestRunIsolated covers the tests running with every directory variable under a fresh home.
//
// The bus address is cleared and xdg is reloaded. The tests' exit code is passed back, and the home
// is removed after. It sets process variables, so it does not run in parallel.
func TestRunIsolated(t *testing.T) {
	keep(t)
	t.Setenv(busAddress, "unix:path=/run/user/1000/bus")

	var home string

	runner := mocks.NewMockRunner(t)
	runner.EXPECT().Run().RunAndReturn(func() int {
		home = os.Getenv("HOME")

		for key, want := range variables(home) {
			assert.Equal(t, want, os.Getenv(key), key)
		}

		_, set := os.LookupEnv(busAddress)
		assert.False(t, set)
		assert.Equal(t, filepath.Join(home, "config"), xdg.ConfigHome)
		assert.DirExists(t, home)

		return 3
	})

	assert.Equal(t, 3, RunIsolated(runner))
	require.NotEmpty(t, home)
	assert.NoDirExists(t, home)
}

// TestRunIsolatedNoTempDir covers a temporary directory that cannot be made. The tests never run
// and the exit code is 1. It sets process variables, so it does not run in parallel.
func TestRunIsolatedNoTempDir(t *testing.T) {
	keep(t)

	missing := filepath.Join(t.TempDir(), "missing")
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, missing)
	}

	assert.Equal(t, 1, RunIsolated(mocks.NewMockRunner(t)))
}

// keep makes the test restore every variable RunIsolated sets and xdg's directories when it
// ends.
//
// Parameters:
//   - t: the test.
func keep(t *testing.T) {
	t.Helper()

	// Cleanups run last first, so registering the reload before the variables makes it read them
	// once they are restored.
	t.Cleanup(xdg.Reload)

	for key := range variables("") {
		t.Setenv(key, os.Getenv(key))
	}
}

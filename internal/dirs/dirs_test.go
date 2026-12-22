// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// setXDG points the XDG base directories at root and reloads the xdg package. It sets environment
// variables and package globals, so tests using it cannot run in parallel.
//
// Parameters:
//   - t: the test.
//   - root: the folder the directories are in.
func setXDG(t *testing.T, root string) {
	t.Helper()

	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	xdg.Reload()
	t.Cleanup(xdg.Reload)
}

// TestResolve covers the default directories.
//
// They are gofi folders under the XDG base directories, with the database and lock in the data
// directory and the cover art cache in the cache directory. The test points the XDG variables at a
// temporary directory and reloads the xdg package, so it does not run in parallel.
func TestResolve(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)

	d, err := Resolve("")
	require.NoError(t, err)

	assert.Equal(t, Dirs{
		Data:    filepath.Join(root, "data", "gofi"),
		Config:  filepath.Join(root, "config", "gofi"),
		Cache:   filepath.Join(root, "cache", "gofi"),
		State:   filepath.Join(root, "state", "gofi"),
		Runtime: filepath.Join(root, "run", "gofi"),
		Temp:    tempDir(),
	}, d)
	assert.Equal(t, filepath.Join(root, "data", "gofi", "gofi.db"), d.Database())
	assert.Equal(t, filepath.Join(root, "data", "gofi", "gofi.lock"), d.Lock())
	assert.Equal(t, filepath.Join(root, "cache", "gofi", "art"), d.Art())
	assert.Equal(t, filepath.Join(root, "state", "gofi", "gofi.log"), d.Log())
	assert.Equal(t, filepath.Join(root, "cache", "gofi", "radio-search.json"), d.RadioSearch())
	assert.Equal(t, filepath.Join(root, "data", "gofi", "secrets.age"), d.SecretsFile())
	assert.Equal(t, filepath.Join(root, "config", "gofi", "themes"), d.Themes())
}

// TestResolveDataOverride covers that a relative data override is made absolute and leaves the
// other directories alone. It sets the environment and working directory, so it does not run in
// parallel.
func TestResolveDataOverride(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)
	t.Chdir(root)

	d, err := Resolve("portable")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(root, "portable"), d.Data, "a relative override is made absolute")
	assert.Equal(t, filepath.Join(root, "config", "gofi"), d.Config, "only data is overridden")
}

// TestEnsure covers that Ensure creates every directory with private permissions and can run twice.
// It points the XDG variables at a temporary directory and reloads the xdg package, so it does not
// run in parallel.
func TestEnsure(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)

	d, err := Resolve("")
	require.NoError(t, err)
	require.NoError(t, d.Ensure())
	require.NoError(t, d.Ensure(), "ensuring twice is fine")

	for _, dir := range []string{d.Data, d.Config, d.Cache, d.State, d.Runtime} {
		info, statErr := os.Stat(dir)
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
		assert.Equal(t, os.FileMode(privateMode), info.Mode().Perm(), dir)
	}
}

// TestEnsureFails covers that Ensure reports an error when a directory cannot be created.
func TestEnsureFails(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	blocker := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	d := Dirs{Data: filepath.Join(blocker, "data")}
	require.Error(t, d.Ensure())
}

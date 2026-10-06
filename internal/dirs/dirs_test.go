// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dirs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setXDG points the XDG base directories at root. Tests using it cannot run in parallel.
func setXDG(t *testing.T, root string) {
	t.Helper()

	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	xdg.Reload()
	t.Cleanup(xdg.Reload)
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)

	d, err := Resolve("")
	require.NoError(t, err)

	assert.Equal(t, Dirs{
		Data:   filepath.Join(root, "data", "gofi"),
		Config: filepath.Join(root, "config", "gofi"),
		Cache:  filepath.Join(root, "cache", "gofi"),
		State:  filepath.Join(root, "state", "gofi"),
	}, d)
	assert.Equal(t, filepath.Join(root, "data", "gofi", "gofi.db"), d.Database())
	assert.Equal(t, filepath.Join(root, "data", "gofi", "gofi.lock"), d.Lock())
}

func TestResolveDataOverride(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)
	t.Chdir(root)

	d, err := Resolve("portable")
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(root, "portable"), d.Data, "a relative override is made absolute")
	assert.Equal(t, filepath.Join(root, "config", "gofi"), d.Config, "only data is overridden")
}

func TestEnsure(t *testing.T) {
	root := t.TempDir()
	setXDG(t, root)

	d, err := Resolve("")
	require.NoError(t, err)
	require.NoError(t, d.Ensure())
	require.NoError(t, d.Ensure(), "ensuring twice is fine")

	for _, dir := range []string{d.Data, d.Config, d.Cache, d.State} {
		info, statErr := os.Stat(dir)
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
		assert.Equal(t, os.FileMode(privateMode), info.Mode().Perm(), dir)
	}
}

func TestEnsureFails(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	d := Dirs{Data: filepath.Join(blocker, "data")}
	require.Error(t, d.Ensure())
}

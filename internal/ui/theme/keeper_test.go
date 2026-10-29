// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// userTheme returns Dusk, a theme the user made with the colors of gofi-dark.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Theme: the theme.
func userTheme(t *testing.T) *Theme {
	t.Helper()

	dark, err := Resolve(builtins(t), "gofi-dark", Dark)
	require.NoError(t, err)

	values := make(map[Token]string, len(Tokens()))
	for _, tok := range Tokens() {
		values[tok] = dark.Value(tok)
	}

	th, err := New("dusk", "Dusk", Dark, values)
	require.NoError(t, err)

	return th
}

// TestKeeper covers reading a theme file named from the home directory and keeping the theme it
// imports in the themes directory under an ASCII ID. It also covers reading the directory back,
// a second keep refused, and a file that is not there.
func TestKeeper(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	dir := filepath.Join(home, "theme-files-test")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	themes := builtins(t)
	rose, err := Resolve(themes, "rose-pine-moon", Dark)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mine.toml"), rose.Encode(), 0o600))

	keeper := NewKeeper(filepath.Join(t.TempDir(), "themes"))

	imported, err := keeper.ReadTheme(t.Context(), "~/theme-files-test/mine.toml", themes)
	require.NoError(t, err)
	assert.Equal(t, FormatGofi, imported.Format)
	assert.Equal(t, "rose-pine-moon-2", imported.Original.ID, "the built-in theme has its ID")
	assert.Equal(t, "Rosé Pine Moon 2", imported.Original.Name)

	none, err := keeper.LoadThemes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none, "the themes directory is not there yet")

	require.NoError(t, keeper.KeepTheme(t.Context(), imported.Adjusted))
	require.ErrorIs(t, keeper.KeepTheme(t.Context(), imported.Adjusted), ErrThemeTaken)

	kept, err := keeper.LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "rose-pine-moon-2", kept[0].ID, "the kept theme reads back under its ID")

	_, err = keeper.ReadTheme(t.Context(), filepath.Join(dir, "missing.toml"), themes)
	require.ErrorIs(t, err, os.ErrNotExist)

	path, err := expandHome("/abs/path")
	require.NoError(t, err)
	assert.Equal(t, "/abs/path", path)
}

// TestKeeperSave covers the theme editor's saves: a new theme kept in a new file named by its
// ID, a second new theme of that ID refused, and a change written over the file.
func TestKeeperSave(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	keeper := NewKeeper(dir)
	th := userTheme(t)

	path, err := keeper.CreateTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "dusk.toml"), path)

	_, err = keeper.CreateTheme(t.Context(), th)
	require.ErrorIs(t, err, ErrThemeTaken)

	light, err := Resolve(builtins(t), "gofi-light", Light)
	require.NoError(t, err)

	values := make(map[Token]string, len(Tokens()))
	for _, tok := range Tokens() {
		values[tok] = light.Value(tok)
	}

	changed, err := New("dusk", "Dusk", Light, values)
	require.NoError(t, err)

	path, err = keeper.ReplaceTheme(t.Context(), changed)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, changed.Encode(), data)
}

// TestKeeperExport covers exporting a built-in theme as gofi TOML into the themes directory's
// exported folder, which only the user can open and read. A second export writes over the
// first. The themes directory still loads without a failure afterwards, since gofi does not
// read the exported folder as kept themes. A folder that cannot be made fails.
func TestKeeperExport(t *testing.T) {
	t.Parallel()

	themes := builtins(t)
	mocha, err := Resolve(themes, "catppuccin-mocha", Dark)
	require.NoError(t, err)

	dir := filepath.Join(t.TempDir(), "themes")
	keeper := NewKeeper(dir)

	path, err := keeper.ExportTheme(t.Context(), mocha)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "exported", "catppuccin-mocha.toml"), path)

	_, err = keeper.ExportTheme(t.Context(), mocha)
	require.NoError(t, err, "a theme exported before is written again")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, mocha.Encode(), data)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	folder, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), folder.Mode().Perm())

	parsed, err := Parse(mocha.ID, data)
	require.NoError(t, err)
	assert.Equal(t, mocha.Name, parsed.Name)

	kept, err := LoadDir(dir, themes)
	require.NoError(t, err, "the exported folder holds no kept themes")
	assert.Empty(t, kept)

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	_, err = NewKeeper(blocked).ExportTheme(t.Context(), mocha)
	require.Error(t, err)
}

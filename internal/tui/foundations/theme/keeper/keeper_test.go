// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keeper

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// userTheme returns Dusk. The user made that theme with the colors of gofi-dark and the changes.
//
// Parameters:
//   - t: the test.
//   - changes: the colors that differ from gofi-dark, as "#RRGGBB", by token, or nil.
//
// Returns:
//   - *theme.Theme: the theme.
func userTheme(t *testing.T, changes map[theme.Token]string) *theme.Theme {
	t.Helper()

	dark, err := theme.Resolve(builtins(t), "gofi-dark", theme.Dark)
	require.NoError(t, err)

	values := make(map[theme.Token]string, len(theme.Tokens()))
	for _, tok := range theme.Tokens() {
		values[tok] = dark.Value(tok)
	}

	maps.Copy(values, changes)

	th, err := theme.New("dusk", "Dusk", theme.Dark, values)
	require.NoError(t, err)

	return th
}

// TestKeeper covers keeping a theme in the themes directory and reading the directory back. It has
// none before the directory is there and the theme after it is kept. A second keep is refused.
func TestKeeper(t *testing.T) {
	t.Parallel()

	keeper := NewKeeper(filepath.Join(t.TempDir(), "themes"))
	dusk := userTheme(t, nil)

	none, err := keeper.LoadThemes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none, "the themes directory is not there yet")

	require.NoError(t, keeper.KeepTheme(t.Context(), dusk))
	require.ErrorIs(t, keeper.KeepTheme(t.Context(), dusk), ErrThemeTaken)

	kept, err := keeper.LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "dusk", kept[0].ID, "the kept theme reads back under its ID")
}

// TestKeeperSave covers the theme editor's saves. A new theme is kept in a new file named by its
// ID, and a second new theme of that ID is refused. A change is written over the file.
func TestKeeperSave(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	keeper := NewKeeper(dir)
	th := userTheme(t, nil)

	path, err := keeper.CreateTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "dusk.toml"), path)

	_, err = keeper.CreateTheme(t.Context(), th)
	require.ErrorIs(t, err, ErrThemeTaken)

	light, err := theme.Resolve(builtins(t), "gofi-light", theme.Light)
	require.NoError(t, err)

	values := make(map[theme.Token]string, len(theme.Tokens()))
	for _, tok := range theme.Tokens() {
		values[tok] = light.Value(tok)
	}

	changed, err := theme.New("dusk", "Dusk", theme.Light, values)
	require.NoError(t, err)

	path, err = keeper.ReplaceTheme(t.Context(), changed)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, changed.Encode(), data)
}

// TestKeeperExport covers exporting a built-in theme as gofi TOML into the themes directory's
// exported folder.
//
// Only the user can open and read that folder, and a second export writes over the first. The
// themes directory still loads without a failure afterwards, since gofi does not read the exported
// folder as kept themes, and a folder that cannot be made fails.
func TestKeeperExport(t *testing.T) {
	t.Parallel()

	themes := builtins(t)
	mocha, err := theme.Resolve(themes, "catppuccin-mocha", theme.Dark)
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
	dirstest.AssertMode(t, 0o600, info)

	folder, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	dirstest.AssertMode(t, 0o700, folder)

	parsed, err := theme.Parse(mocha.ID, data)
	require.NoError(t, err)
	assert.Equal(t, mocha.Name, parsed.Name)

	kept, err := loadDir(dir, themes)
	require.NoError(t, err, "the exported folder holds no kept themes")
	assert.Empty(t, kept)

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))

	_, err = NewKeeper(blocked).ExportTheme(t.Context(), mocha)
	require.Error(t, err)
}

// builtins loads the built-in themes, failing the test when they do not parse.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []*theme.Theme: the themes.
func builtins(t *testing.T) []*theme.Theme {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	return themes
}

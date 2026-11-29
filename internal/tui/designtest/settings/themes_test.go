// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestThemeKeeper covers the fake reading every file as the board's import and keeping every
// theme. It also covers the fake recording each, or failing as it is told to.
func TestThemeKeeper(t *testing.T) {
	t.Parallel()

	imported := ThemeImport(t)
	keeper := NewThemeFiles(imported)

	read, err := keeper.ReadTheme(t.Context(), BoardThemeFile, nil)
	require.NoError(t, err)
	assert.Same(t, imported, read)
	assert.Equal(t, "rose-pine-moon", read.Adjusted.ID)
	assert.Len(t, read.Adjustments, 2)

	require.NoError(t, keeper.KeepTheme(t.Context(), imported.Adjusted))

	keeper.ReadErr, keeper.KeepErr = errTest, errTest

	_, err = keeper.ReadTheme(t.Context(), "other", nil)
	require.ErrorIs(t, err, errTest)
	require.ErrorIs(t, keeper.KeepTheme(t.Context(), imported.Adjusted), errTest)

	assert.Equal(t, []string{BoardThemeFile, "other"}, keeper.Reads)
	assert.Equal(t, []*theme.Theme{imported.Adjusted, imported.Adjusted}, keeper.Kept)
	assert.NotEmpty(t, BuiltinThemes(t))

	keeper.Loaded = []*theme.Theme{imported.Adjusted}

	loaded, err := keeper.LoadThemes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []*theme.Theme{imported.Adjusted}, loaded)

	keeper.LoadErr = errTest

	_, err = keeper.LoadThemes(t.Context())
	require.ErrorIs(t, err, errTest)
	assert.Equal(t, 2, keeper.Loads)
}

// TestThemeKeeperSaves covers the fake recording the themes the theme editor saves and the
// Settings view exports. It also covers the fake answering with the paths it holds, or failing as
// it is told to.
func TestThemeKeeperSaves(t *testing.T) {
	t.Parallel()

	th := UserTheme(t)
	keeper := NewThemeFiles(nil)
	keeper.SavePath, keeper.ExportPath = "/themes/dusk.toml", "/themes/exported/dusk.toml"

	path, err := keeper.CreateTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, keeper.SavePath, path)

	path, err = keeper.ReplaceTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, keeper.SavePath, path)

	path, err = keeper.ExportTheme(t.Context(), th)
	require.NoError(t, err)
	assert.Equal(t, keeper.ExportPath, path)

	keeper.SaveErr, keeper.ExportErr = errTest, errTest

	_, err = keeper.CreateTheme(t.Context(), th)
	require.ErrorIs(t, err, errTest)
	_, err = keeper.ReplaceTheme(t.Context(), th)
	require.ErrorIs(t, err, errTest)
	_, err = keeper.ExportTheme(t.Context(), th)
	require.ErrorIs(t, err, errTest)

	assert.Equal(t, []*theme.Theme{th, th}, keeper.Created)
	assert.Equal(t, []*theme.Theme{th, th}, keeper.Replaced)
	assert.Equal(t, []*theme.Theme{th, th}, keeper.Exported)
}

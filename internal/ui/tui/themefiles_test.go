// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestThemeFiles covers reading a theme file named from the home directory, keeping the theme it
// imports in the themes directory, keeping it twice refused, and a file that is not there.
func TestThemeFiles(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	dir := filepath.Join(home, "theme-files-test")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	themes := builtinThemes(t)
	rose, err := theme.Resolve(themes, "rose-pine-moon", theme.Dark)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mine.toml"), rose.Encode(), 0o600))

	files := themeFiles{dir: filepath.Join(t.TempDir(), "themes")}

	imported, err := files.ReadTheme(t.Context(), "~/theme-files-test/mine.toml", themes)
	require.NoError(t, err)
	assert.Equal(t, theme.FormatGofi, imported.Format)
	assert.Equal(t, "rosé-pine-moon-2", imported.Original.ID, "the built-in theme has its name")

	require.NoError(t, files.KeepTheme(t.Context(), imported.Adjusted))
	require.ErrorIs(t, files.KeepTheme(t.Context(), imported.Adjusted), theme.ErrThemeTaken)

	_, err = files.ReadTheme(t.Context(), filepath.Join(dir, "missing.toml"), themes)
	require.ErrorIs(t, err, os.ErrNotExist)

	path, err := expandHome("/abs/path")
	require.NoError(t, err)
	assert.Equal(t, "/abs/path", path)
}

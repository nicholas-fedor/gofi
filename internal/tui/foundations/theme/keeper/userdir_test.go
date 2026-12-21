// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keeper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSaveLoadDir covers keeping a theme in a new directory only the user can read and reading
// it back by its file name. A second keep is refused, and a directory that is not there is read
// as an empty one.
func TestSaveLoadDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	th := userTheme(t, nil)

	path, err := SaveDir(dir, th)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "dusk.toml"), path)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm())

	dirInfo, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(dirMode), dirInfo.Mode().Perm())

	_, err = SaveDir(dir, th)
	require.ErrorIs(t, err, ErrThemeTaken)

	kept, err := loadDir(dir, builtins(t))
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "dusk", kept[0].ID)
	assert.Equal(t, "Dusk", kept[0].Name)
	assert.Equal(t, th.Encode(), kept[0].Encode())

	none, err := loadDir(filepath.Join(t.TempDir(), "none"), builtins(t))
	require.NoError(t, err)
	assert.Empty(t, none)
}

// TestLoadDirSkips covers a kept file that does not parse and one whose ID a built-in theme or
// a family has. Both are left out with their failures while the others load. Files of other
// kinds and folders are skipped.
func TestLoadDirSkips(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	th := userTheme(t, nil)

	for name, data := range map[string][]byte{
		"good.toml": th.Encode(), "gofi-dark.toml": th.Encode(), "nord.toml": th.Encode(),
		"broken.toml": []byte("name = \n"), "notes.txt": []byte("not a theme"),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), data, fileMode))
	}

	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub.toml"), dirMode))

	kept, err := loadDir(dir, builtins(t))
	require.ErrorIs(t, err, ErrThemeTaken)
	require.ErrorIs(t, err, theme.ErrInvalidTheme)
	require.Len(t, kept, 1)
	assert.Equal(t, "good", kept[0].ID)
}

// TestReplaceDir covers keeping a theme in a new directory and writing it again over its own file
// with new colors. The file is one only the user can read, no temporary file is left behind, and a
// directory that cannot be made fails.
func TestReplaceDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	th := userTheme(t, nil)

	path, err := replaceDir(dir, th)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "dusk.toml"), path)

	again := userTheme(t, map[theme.Token]string{theme.Accent: "#7BD88F"})

	_, err = replaceDir(dir, again)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, again.Encode(), data)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(fileMode), info.Mode().Perm())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)

	blocked := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocked, nil, fileMode))

	_, err = replaceDir(filepath.Join(blocked, "themes"), th)
	require.Error(t, err)
}

// TestLoadAll covers the themes to choose from. The built-in set comes first and then the ones the
// themes directory keeps. A file that is no theme is left out with its failure returned. A
// directory that is not there is read as an empty one.
func TestLoadAll(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.toml"), []byte("not = [a theme"), 0o600))

	themes, err := LoadAll(dir)
	require.Error(t, err)
	assert.Len(t, themes, len(builtin))
	assert.Equal(t, builtin[0].ID, themes[0].ID)

	themes, err = LoadAll(filepath.Join(dir, "none"))
	require.NoError(t, err)
	assert.Len(t, themes, len(builtin))
}

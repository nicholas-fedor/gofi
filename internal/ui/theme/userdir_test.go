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

// TestSaveLoadDir covers keeping a theme in a new directory only the user can read, reading it
// back by its file name, keeping it twice refused, and a directory that is not there holding
// no theme.
func TestSaveLoadDir(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	th := changed(t, "gofi-dark", nil)
	th.ID, th.Name = "dusk", "Dusk"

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

	kept, err := LoadDir(dir, builtins(t))
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "dusk", kept[0].ID)
	assert.Equal(t, "Dusk", kept[0].Name)
	assert.Equal(t, th.Encode(), kept[0].Encode())

	none, err := LoadDir(filepath.Join(t.TempDir(), "none"), builtins(t))
	require.NoError(t, err)
	assert.Empty(t, none)
}

// TestLoadDirSkips covers a kept file that does not parse and one whose ID a built-in theme or
// a family has being left out, with their failures, while the others load, and files of other
// kinds and folders skipped.
func TestLoadDirSkips(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	th := changed(t, "gofi-dark", nil)

	for name, data := range map[string][]byte{
		"good.toml": th.Encode(), "gofi-dark.toml": th.Encode(), "nord.toml": th.Encode(),
		"broken.toml": []byte("name = \n"), "notes.txt": []byte("not a theme"),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), data, fileMode))
	}

	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub.toml"), dirMode))

	kept, err := LoadDir(dir, builtins(t))
	require.ErrorIs(t, err, ErrThemeTaken)
	require.ErrorIs(t, err, ErrInvalidTheme)
	require.Len(t, kept, 1)
	assert.Equal(t, "good", kept[0].ID)
}

// TestReadImport covers reading a file for import, a file larger than gofi reads, one that is not
// there, and one that is not a theme.
func TestReadImport(t *testing.T) {
	t.Parallel()

	imported, err := ReadImport(filepath.Join("testdata", "import", "tomorrow-night.yaml"), builtins(t))
	require.NoError(t, err)
	assert.Equal(t, "Tomorrow Night", imported.Original.Name)

	dir := t.TempDir()
	large := filepath.Join(dir, "large")
	require.NoError(t, os.WriteFile(large, make([]byte, maxFileSize+1), fileMode))

	_, err = ReadImport(large, nil)
	require.ErrorIs(t, err, ErrTooLarge)

	_, err = ReadImport(filepath.Join(dir, "missing"), nil)
	require.ErrorIs(t, err, os.ErrNotExist)

	notes := filepath.Join(dir, "notes")
	require.NoError(t, os.WriteFile(notes, []byte("hello\n"), fileMode))

	_, err = ReadImport(notes, nil)
	require.ErrorIs(t, err, ErrUnknownFormat)
}

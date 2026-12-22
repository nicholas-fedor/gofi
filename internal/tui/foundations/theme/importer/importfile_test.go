// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// TestMain runs the tests with the home and XDG directories in a temporary directory. The theme
// files read from the home directory are then never the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestImportFormats covers each format told apart by what its file contains. The theme takes the
// name in the file or else the file's name title-cased. An ID or a name that a theme already has
// takes a number.
func TestImportFormats(t *testing.T) {
	t.Parallel()

	taken := builtins(t)
	gofiDark, err := theme.Resolve(taken, "gofi-dark", theme.Dark)
	require.NoError(t, err)

	// tests lists each file with the format, ID, and name it imports as.
	tests := []struct {
		// data is the file.
		data []byte
		// file is the file's name.
		file string
		// format is the format it reads as.
		format string
		// id is the ID it takes.
		id string
		// name is the name it takes.
		name string
	}{
		{
			data: fixture(t, "rose-pine-moon"), file: "/home/me/themes/rose-pine-moon", format: FormatGhostty,
			id: "rose-pine-moon-2", name: "Rose Pine Moon 2",
		},
		{
			data: fixture(t, "tomorrow-night.yaml"), file: "tomorrow-night.yaml", format: formatBase16,
			id: "tomorrow-night", name: "Tomorrow Night",
		},
		{
			data: fixture(t, "paper-light.yaml"), file: "paper.yaml", format: formatBase24, id: "paper-light",
			name: "Paper Light",
		},
		{data: gofiDark.Encode(), file: "mine.toml", format: formatGofi, id: "gofi-dark-2", name: "gofi Dark 2"},
	}

	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			t.Parallel()

			imported, importErr := importData(tt.file, tt.data, taken)
			require.NoError(t, importErr)
			assert.Equal(t, tt.format, imported.Format)
			assert.Equal(t, tt.id, imported.Original.ID)
			assert.Equal(t, tt.name, imported.Original.Name)
			assert.Equal(t, tt.id, imported.Adjusted.ID)
			assert.Empty(t, imported.Unmet)
		})
	}

	_, err = importData("notes.txt", []byte("shopping: milk\n"), taken)
	require.ErrorIs(t, err, errUnknownFormat)

	_, err = importData("bad.yaml", []byte("base00: \"zz\"\n"), taken)
	require.ErrorIs(t, err, theme.ErrInvalidTheme)
}

// TestImportAdjusts covers a theme whose colors do not meet the contrast policy. It comes with
// an adjusted copy that meets the policy, and the original is left as the file gives it.
func TestImportAdjusts(t *testing.T) {
	t.Parallel()

	dark, err := theme.Resolve(builtins(t), "gofi-dark", theme.Dark)
	require.NoError(t, err)

	colors := make(map[theme.Token]string, len(theme.Tokens()))
	for _, tok := range theme.Tokens() {
		colors[tok] = dark.Value(tok)
	}

	colors[theme.TextDim] = "#4A5A60"

	dim, err := theme.New("changed", "Dim", dark.Appearance, colors)
	require.NoError(t, err)

	imported, err := importData("dim.toml", dim.Encode(), builtins(t))
	require.NoError(t, err)
	require.Len(t, imported.Adjustments, 1)
	assert.Equal(t, theme.TextDim, imported.Adjustments[0].Token)
	assert.NotEmpty(t, theme.Unmet(imported.Original))
	assert.Empty(t, imported.Unmet)
}

// TestFreeID covers a free ID and name kept as they are, a family's ID taking a number, a name a
// theme has taking one too, and the next number when the first is taken.
func TestFreeID(t *testing.T) {
	t.Parallel()

	taken := builtins(t)

	id, name := freeID(taken, "dusk", "Dusk")
	assert.Equal(t, []string{"dusk", "Dusk"}, []string{id, name})

	id, name = freeID(taken, "catppuccin", "Catppuccin")
	assert.Equal(t, []string{"catppuccin-2", "Catppuccin 2"}, []string{id, name})

	id, name = freeID(taken, "mine", "Nord")
	assert.Equal(t, []string{"mine-2", "Nord 2"}, []string{id, name})

	second := &theme.Theme{ID: "dusk-2", Name: "Dusk 2", Appearance: theme.Dark}
	id, name = freeID(append(taken, &theme.Theme{ID: "dusk", Name: "Dusk", Appearance: theme.Dark}, second),
		"dusk", "Dusk")
	assert.Equal(t, []string{"dusk-3", "Dusk 3"}, []string{id, name})
}

// TestTitleCase covers file names turned into theme names, split at "-", "_", and ".", with their
// accents kept.
func TestTitleCase(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Rose Pine Moon", titleCase("rose-pine-moon"))
	assert.Equal(t, "Gruvbox Material Dark", titleCase("gruvbox_material.dark"))
	assert.Equal(t, "Rosé Pine Moon", titleCase("rosé-pine-moon"))
}

// TestImportKeepsASCIIIDs covers a theme whose name has accents, kept and read back.
//
// Its ID and its file name are the same ASCII text, which every file system returns unchanged, so
// the ID the import gave is the one the themes directory reads. The name is read back with its
// accents.
func TestImportKeepsASCIIIDs(t *testing.T) {
	t.Parallel()

	taken := builtins(t)
	dir := t.TempDir()

	// files lists each theme file, by the name the import reads it under, with the ID and name it
	// takes. The first gives its own name, and the second takes its file's name.
	files := []struct {
		// data is the file.
		data []byte
		// file is the file's name.
		file string
		// id is the ID it takes.
		id string
		// name is the name it takes.
		name string
	}{
		{
			data: fixture(t, "rose-pine-moon"), file: "rosé-pine-moon", id: "rose-pine-moon-2",
			name: "Rosé Pine Moon 2",
		},
		{
			data: []byte(strings.Replace(string(fixture(t, "tomorrow-night.yaml")), "Tomorrow Night",
				"Ærøskøbing Straße", 1)),
			file: "scheme.yaml", id: "aeroskobing-strasse", name: "Ærøskøbing Straße",
		},
	}

	for _, tt := range files {
		imported, err := importData(tt.file, tt.data, taken)
		require.NoError(t, err, tt.file)
		assert.Equal(t, tt.id, imported.Adjusted.ID, tt.file)
		assert.Equal(t, tt.name, imported.Adjusted.Name, tt.file)

		path, err := keeper.SaveDir(dir, imported.Adjusted)
		require.NoError(t, err, tt.file)
		assert.Equal(t, tt.id+theme.FileExt, filepath.Base(path), tt.file)
	}

	kept, err := keeper.NewKeeper(dir).LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, len(files))

	for _, tt := range files {
		found, resolveErr := theme.Resolve(kept, tt.id, theme.Dark)
		require.NoError(t, resolveErr, tt.id)
		assert.Equal(t, tt.name, found.Name, tt.id)
	}
}

// TestReadImport covers reading a file for import, a file larger than gofi reads, one that is not
// there, and one that is not a theme.
func TestReadImport(t *testing.T) {
	t.Parallel()

	imported, err := ReadImport(filepath.Join("testdata", "import", "tomorrow-night.yaml"), builtins(t))
	require.NoError(t, err)
	assert.Equal(t, "Tomorrow Night", imported.Original.Name)

	// oversized is one byte more than the 1 MiB gofi reads.
	const oversized = 1<<20 + 1

	dir := t.TempDir()
	large := filepath.Join(dir, "large")
	require.NoError(t, os.WriteFile(large, make([]byte, oversized), 0o600))

	_, err = ReadImport(large, nil)
	require.ErrorContains(t, err, "theme file is too large")

	_, err = ReadImport(filepath.Join(dir, "missing"), nil)
	require.ErrorIs(t, err, os.ErrNotExist)

	notes := filepath.Join(dir, "notes")
	require.NoError(t, os.WriteFile(notes, []byte("hello\n"), 0o600))

	_, err = ReadImport(notes, nil)
	require.ErrorIs(t, err, errUnknownFormat)
}

// TestReadTheme covers reading a theme file named from the home directory, which takes an ID and a
// name no theme has, and a file that is not there.
func TestReadTheme(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	dir := filepath.Join(home, "theme-files-test")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	themes := builtins(t)
	rose, err := theme.Resolve(themes, "rose-pine-moon", theme.Dark)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mine.toml"), rose.Encode(), 0o600))

	imported, err := ReadTheme(t.Context(), "~/theme-files-test/mine.toml", themes)
	require.NoError(t, err)
	assert.Equal(t, formatGofi, imported.Format)
	assert.Equal(t, "rose-pine-moon-2", imported.Original.ID, "the built-in theme has its ID")
	assert.Equal(t, "Rosé Pine Moon 2", imported.Original.Name)

	_, err = ReadTheme(t.Context(), filepath.Join(dir, "missing.toml"), themes)
	require.ErrorIs(t, err, os.ErrNotExist)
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

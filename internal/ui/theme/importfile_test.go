// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestImportFormats covers each format told apart by what its file holds, the theme named by
// the file, or by its file name when it gives no name, and an ID or name a theme has taking a
// number.
func TestImportFormats(t *testing.T) {
	t.Parallel()

	taken := builtins(t)
	gofiDark, err := Resolve(taken, "gofi-dark", Dark)
	require.NoError(t, err)

	// tests lists each file with the format, ID and name it imports as.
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
			data: fixture(t, "tomorrow-night.yaml"), file: "tomorrow-night.yaml", format: FormatBase16,
			id: "tomorrow-night", name: "Tomorrow Night",
		},
		{
			data: fixture(t, "paper-light.yaml"), file: "paper.yaml", format: FormatBase24, id: "paper-light",
			name: "Paper Light",
		},
		{data: gofiDark.Encode(), file: "mine.toml", format: FormatGofi, id: "gofi-dark-2", name: "gofi Dark 2"},
	}

	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			t.Parallel()

			imported, importErr := Import(tt.file, tt.data, taken)
			require.NoError(t, importErr)
			assert.Equal(t, tt.format, imported.Format)
			assert.Equal(t, tt.id, imported.Original.ID)
			assert.Equal(t, tt.name, imported.Original.Name)
			assert.Equal(t, tt.id, imported.Adjusted.ID)
			assert.Empty(t, imported.Unmet)
		})
	}

	_, err = Import("notes.txt", []byte("shopping: milk\n"), taken)
	require.ErrorIs(t, err, ErrUnknownFormat)

	_, err = Import("bad.yaml", []byte("base00: \"zz\"\n"), taken)
	require.ErrorIs(t, err, ErrInvalidTheme)
}

// TestImportAdjusts covers a theme whose colors fall short coming with an adjusted copy that
// meets the contrast policy, and the original left as the file gives it.
func TestImportAdjusts(t *testing.T) {
	t.Parallel()

	dim := changed(t, "gofi-dark", map[Token]string{TextDim: "#4A5A60"})
	dim.Name = "Dim"

	imported, err := Import("dim.toml", dim.Encode(), builtins(t))
	require.NoError(t, err)
	require.Len(t, imported.Adjustments, 1)
	assert.Equal(t, TextDim, imported.Adjustments[0].Token)
	assert.NotEmpty(t, Unmet(imported.Original))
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

	second := &Theme{colors: nil, ID: "dusk-2", Name: "Dusk 2", Appearance: Dark}
	id, name = freeID(append(taken, &Theme{colors: nil, ID: "dusk", Name: "Dusk", Appearance: Dark}, second),
		"dusk", "Dusk")
	assert.Equal(t, []string{"dusk-3", "Dusk 3"}, []string{id, name})
}

// TestTitleCase covers file names turned into theme names, split at dashes, underscores and
// dots, with their accents kept.
func TestTitleCase(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Rose Pine Moon", titleCase("rose-pine-moon"))
	assert.Equal(t, "Gruvbox Material Dark", titleCase("gruvbox_material.dark"))
	assert.Equal(t, "Rosé Pine Moon", titleCase("rosé-pine-moon"))
}

// TestImportKeepsASCIIIDs covers a theme whose name carries accents kept and read back: its ID
// and its file name are the same ASCII text, which every file system hands back unchanged, so
// the ID the import gave is the one the themes directory reads, while the name keeps its accents.
func TestImportKeepsASCIIIDs(t *testing.T) {
	t.Parallel()

	taken := builtins(t)
	dir := t.TempDir()

	// files lists each theme file, by the name the import reads it under, with the ID and name
	// it takes: one the file names, and one named by its file name.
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
		imported, err := Import(tt.file, tt.data, taken)
		require.NoError(t, err, tt.file)
		assert.Equal(t, tt.id, imported.Adjusted.ID, tt.file)
		assert.Equal(t, tt.name, imported.Adjusted.Name, tt.file)

		path, err := SaveDir(dir, imported.Adjusted)
		require.NoError(t, err, tt.file)
		assert.Equal(t, tt.id+themeExt, filepath.Base(path), tt.file)
	}

	kept, err := LoadDir(dir, taken)
	require.NoError(t, err)
	require.Len(t, kept, len(files))

	for _, tt := range files {
		found, resolveErr := Resolve(kept, tt.id, Dark)
		require.NoError(t, resolveErr, tt.id)
		assert.Equal(t, tt.name, found.Name, tt.id)
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	themeflags "github.com/nicholas-fedor/gofi/internal/cli/flags/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// tomorrowNight is the Tomorrow Night base16 scheme, whose comment gray falls short of the dim
// text's contrast on its selection background.
const tomorrowNight = `scheme: "Tomorrow Night"
author: "Chris Kempson"
base00: "1d1f21"
base01: "282a2e"
base02: "373b41"
base03: "969896"
base04: "b4b7b4"
base05: "c5c8c6"
base06: "e0e0e0"
base07: "ffffff"
base08: "cc6666"
base09: "de935f"
base0A: "f0c674"
base0B: "b5bd68"
base0C: "8abeb7"
base0D: "81a2be"
base0E: "b294bb"
base0F: "a3685a"
`

// writeFile writes data to a new file named name.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//   - data: its content.
//
// Returns:
//   - string: the file's path.
func writeFile(t *testing.T, name, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))

	return path
}

// TestImport covers:
//   - importing a scheme, whose colors are adjusted for contrast and kept in the themes directory.
//   - importing it again, which takes a number.
//   - keeping the original colors.
//   - a file that is not a theme.
func TestImport(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "themes")
	scheme := writeFile(t, "tomorrow-night.yaml", tomorrowNight)

	var out, errOut bytes.Buffer

	require.NoError(t, importTheme(&out, &errOut, dir, scheme, &themeflags.ImportFlags{KeepOriginal: false}))
	assert.Contains(t, out.String(), "Imported Tomorrow Night as tomorrow-night (base16).\n")
	assert.Contains(t, out.String(), "for contrast: ")
	assert.Contains(t, out.String(), "gofi config set ui.theme tomorrow-night.")
	assert.Empty(t, errOut.String())

	kept, err := keeper.NewKeeper(dir).LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Empty(t, theme.Unmet(kept[0]), "the adjusted colors are kept")

	out.Reset()
	require.NoError(t, importTheme(&out, &errOut, dir, scheme, &themeflags.ImportFlags{KeepOriginal: true}))
	assert.Contains(t, out.String(), "Imported Tomorrow Night 2 as tomorrow-night-2 (base16).\nKept the original")
	assert.Contains(t, out.String(), "stay below the contrast policy.")

	kept, err = keeper.NewKeeper(dir).LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 2)

	err = importTheme(&out, &errOut, dir, writeFile(t, "notes.txt", "milk\n"), &themeflags.ImportFlags{KeepOriginal: false})
	require.ErrorIs(t, err, importer.ErrUnknownFormat)
}

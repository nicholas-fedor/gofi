// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	themeflags "github.com/nicholas-fedor/gofi/internal/cli/flags/theme"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestExport covers writing a built-in theme to standard output.
//
// It covers writing a family's dark theme and a kept theme to a file only the user can read, and a
// name no theme has. A kept file that does not load is reported, and the others still export.
func TestExport(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var out, errOut bytes.Buffer

	require.NoError(t, exportTheme(&out, &errOut, dir, "nord", ""))
	assert.True(t, strings.HasPrefix(out.String(), "name = \"Nord\"\n"))

	path := filepath.Join(t.TempDir(), "catppuccin.toml")
	require.NoError(t, exportTheme(&out, &errOut, dir, "catppuccin", path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "name = \"Catppuccin Mocha\"")

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, exportMode, info)

	require.NoError(t, importTheme(&out, &errOut, dir, writeFile(t, "tomorrow-night.yaml", tomorrowNight),
		&themeflags.ImportFlags{KeepOriginal: false}))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.toml"), []byte("name =\n"), 0o600))

	out.Reset()
	require.NoError(t, exportTheme(&out, &errOut, dir, "tomorrow-night", ""))
	assert.Contains(t, out.String(), "name = \"Tomorrow Night\"")
	assert.Contains(t, errOut.String(), "some kept themes did not load")

	require.ErrorIs(t, exportTheme(&out, &errOut, dir, "nowhere", ""), errUnknownTheme)
	require.Error(t, exportTheme(&out, &errOut, dir, "nord", filepath.Join(t.TempDir(), "no", "dir.toml")))
}

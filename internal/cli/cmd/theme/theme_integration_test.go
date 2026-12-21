// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
)

// gofi runs the root command with arguments.
//
// Parameters:
//   - t: the test.
//   - args: the command line.
//
// Returns:
//   - string: what the command wrote.
//   - error: the command's failure.
func gofi(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", t.TempDir()}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// TestThemeCommands covers importing a Ghostty theme into the themes directory under the XDG config
// directory, with and without --keep-original.
//
// The import takes a number, since a built-in theme has its name. The test also covers exporting
// the theme to standard output and to a file, and the commands' argument counts. The test runs
// alone because the commands share the themes directory TestMain sets.
func TestThemeCommands(t *testing.T) {
	lines := make([]string, 0, 18)
	lines = append(lines, "background = 232136", "foreground = e0def4")

	for i, hex := range []string{
		"393552", "eb6f92", "3e8fb0", "f6c177", "9ccfd8", "c4a7e7", "ea9a97", "e0def4",
		"6e6a86", "eb6f92", "3e8fb0", "f6c177", "9ccfd8", "c4a7e7", "ea9a97", "e0def4",
	} {
		lines = append(lines, "palette = "+strconv.Itoa(i)+"=#"+hex)
	}

	ghostty := strings.Join(lines, "\n") + "\n"

	// The themes directory lasts longer than the test. Removing it starts a run with no theme
	// imported.
	themesDir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "gofi", "themes")
	require.NoError(t, os.RemoveAll(themesDir))

	path := filepath.Join(t.TempDir(), "rose-pine-moon")
	require.NoError(t, os.WriteFile(path, []byte(ghostty), 0o600))

	out, err := gofi(t, "theme", "import", path)
	require.NoError(t, err)
	assert.Contains(t, out, "Imported Rose Pine Moon 2 as rose-pine-moon-2 (Ghostty).")

	_, err = gofi(t, "theme", "import", path, "--keep-original")
	require.NoError(t, err)

	kept, err := keeper.NewKeeper(themesDir).LoadThemes(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 2)

	out, err = gofi(t, "theme", "export", "rose-pine-moon-2")
	require.NoError(t, err)
	assert.Contains(t, out, "name = \"Rose Pine Moon 2\"")

	file := filepath.Join(t.TempDir(), "rose.toml")
	_, err = gofi(t, "theme", "export", "rose-pine-moon-3", file)
	require.NoError(t, err)
	assert.FileExists(t, file)

	_, err = gofi(t, "theme", "import")
	require.Error(t, err)

	_, err = gofi(t, "theme", "export", "a", "b", "c")
	require.Error(t, err)
}

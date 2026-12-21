// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fixture reads a file of testdata/import.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "import", name))
	require.NoError(t, err)

	return data
}

// hexOf returns a token's fixed color as "#RRGGBB".
//
// Parameters:
//   - t: the test.
//   - th: the theme.
//   - tok: the token.
//
// Returns:
//   - string: the color.
func hexOf(t *testing.T, th *theme.Theme, tok theme.Token) string {
	t.Helper()

	rgb, ok := th.RGB(tok)
	require.True(t, ok, "%s is fixed", tok)

	return theme.Hex(rgb)
}

// TestParseGhostty covers Ghostty's Rosé Pine Moon theme. The tokens take the palette, the
// background, and the foreground as the Terminal theme maps the terminal's, and the surfaces are
// mixed from the background toward the foreground. A dark background makes the theme dark.
func TestParseGhostty(t *testing.T) {
	t.Parallel()

	th, err := parseGhostty("rose", "Rose", fixture(t, "rose-pine-moon"))
	require.NoError(t, err)

	for tok, want := range map[theme.Token]string{
		theme.Background: "#232136", theme.Text: "#E0DEF4", theme.TextMuted: "#E0DEF4",
		theme.Accent: "#EA9A97", theme.AccentAlt: "#C4A7E7", theme.AccentFg: "#393552",
		theme.SelectionBg: "#6E6A86", theme.SelectionFg: "#E0DEF4", theme.Error: "#EB6F92",
		theme.Success: "#3E8FB0", theme.Warning: "#F6C177", theme.Border: "#6E6A86",
		theme.TextDim: "#6E6A86",
	} {
		assert.Equal(t, want, hexOf(t, th, tok), "%s", tok)
	}

	surface := theme.Mix(mustHex(t, "#232136"), mustHex(t, "#e0def4"), surfaceMix)
	assert.Equal(t, theme.Hex(surface), hexOf(t, th, theme.Surface))
	assert.Equal(t, theme.Dark, th.Appearance)
	assert.Equal(t, "Rose", th.Name)
}

// TestParseGhosttyFails covers a file without its foreground, a palette entry that is not a
// number and a color, a bad color, and a file without a palette entry the mapping needs.
func TestParseGhosttyFails(t *testing.T) {
	t.Parallel()

	for name, data := range map[string]string{
		"no foreground": "background = 000000\npalette = 0=#000000\n",
		"bad entry":     "background = 000000\nforeground = ffffff\npalette = zero\n",
		"bad number":    "background = 000000\nforeground = ffffff\npalette = x=#000000\n",
		"bad color":     "background = 00000g\nforeground = ffffff\n",
		"no palette":    "background = 000000\nforeground = ffffff\n",
	} {
		_, err := parseGhostty("bad", "Bad", []byte(data))
		require.ErrorIs(t, err, theme.ErrInvalidTheme, name)
	}

	assert.True(t, looksGhostty([]byte("# a theme\nbackground = 000000\n")))
	assert.False(t, looksGhostty([]byte("name = \"x\"\n")))
}

// TestParseGhosttyLight covers a light background making the theme light.
func TestParseGhosttyLight(t *testing.T) {
	t.Parallel()

	lines := make([]string, 0, paletteColors+2)
	lines = append(lines, "background = #fafafa", "foreground = #202020")

	for i := range paletteColors {
		lines = append(lines, fmt.Sprintf("palette = %d=#808080", i))
	}

	data := strings.Join(lines, "\n")

	th, err := parseGhostty("light", "Light", []byte(data))
	require.NoError(t, err)
	assert.Equal(t, theme.Light, th.Appearance)
}

// mustHex parses "#RRGGBB" for a test.
//
// Parameters:
//   - t: the test.
//   - value: the color.
//
// Returns:
//   - color.RGBA: the color.
func mustHex(t *testing.T, value string) color.RGBA {
	t.Helper()

	c, err := theme.ParseHex(value)
	require.NoError(t, err)

	return c
}

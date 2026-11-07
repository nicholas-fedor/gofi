// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
func hexOf(t *testing.T, th *Theme, tok Token) string {
	t.Helper()

	rgb, ok := th.RGB(tok)
	require.True(t, ok, "%s is fixed", tok)

	return Hex(rgb)
}

// TestParseGhostty covers Rosé Pine Moon as Ghostty ships it. The tokens take the palette, the
// background and the foreground as the Terminal theme maps the terminal's. The surfaces are
// mixed from the background toward the foreground. A dark background makes the theme dark.
func TestParseGhostty(t *testing.T) {
	t.Parallel()

	th, err := ParseGhostty("rose", "Rose", fixture(t, "rose-pine-moon"))
	require.NoError(t, err)

	for tok, want := range map[Token]string{
		Background: "#232136", Text: "#E0DEF4", TextMuted: "#E0DEF4", Accent: "#EA9A97", AccentAlt: "#C4A7E7",
		AccentFg: "#393552", SelectionBg: "#6E6A86", SelectionFg: "#E0DEF4", Error: "#EB6F92", Success: "#3E8FB0",
		Warning: "#F6C177", Border: "#6E6A86", TextDim: "#6E6A86",
	} {
		assert.Equal(t, want, hexOf(t, th, tok), "%s", tok)
	}

	assert.Equal(t, Hex(mix(mustHex(t, "#232136"), mustHex(t, "#e0def4"), surfaceMix)), hexOf(t, th, Surface))
	assert.Equal(t, Dark, th.Appearance)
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
		_, err := ParseGhostty("bad", "Bad", []byte(data))
		require.ErrorIs(t, err, ErrInvalidTheme, name)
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

	th, err := ParseGhostty("light", "Light", []byte(data))
	require.NoError(t, err)
	assert.Equal(t, Light, th.Appearance)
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

	c, err := ParseHex(value)
	require.NoError(t, err)

	return c
}

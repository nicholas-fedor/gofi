// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package importer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// flatScheme returns a flat base16 scheme with each slot a gray of its own, whose name line and
// extra lines come first.
//
// Parameters:
//   - head: the lines before the slots.
//
// Returns:
//   - []byte: the scheme.
func flatScheme(head string) []byte {
	var lines strings.Builder

	lines.WriteString(head)

	for i, slot := range []string{
		"00", "01", "02", "03", "04", "05", "06", "07", "08", "09", "0A", "0B", "0C", "0D", "0E", "0F",
	} {
		lines.WriteString("base" + slot + ": \"" + strings.Repeat(string("0123456789abcdef"[i]), 6) + "\"\n")
	}

	return []byte(lines.String())
}

// TestParseBase16Flat covers Tomorrow Night in the flat layout. Each token takes its slot, and
// the scheme names itself. Its dark background makes it dark.
func TestParseBase16Flat(t *testing.T) {
	t.Parallel()

	th, name, system, err := ParseBase16("tomorrow", fixture(t, "tomorrow-night.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "Tomorrow Night", name)
	assert.Equal(t, systemBase16, system)
	assert.Equal(t, theme.Dark, th.Appearance)

	for tok, want := range map[theme.Token]string{
		theme.Background: "#1D1F21", theme.Surface: "#282A2E", theme.SurfaceAlt: "#373B41",
		theme.TextDim: "#969896", theme.TextMuted: "#B4B7B4", theme.Text: "#C5C8C6",
		theme.SelectionFg: "#E0E0E0", theme.Error: "#CC6666", theme.Warning: "#F0C674",
		theme.Success: "#B5BD68", theme.Accent: "#81A2BE", theme.AccentAlt: "#B294BB",
		theme.AccentFg: "#1D1F21",
	} {
		assert.Equal(t, want, hexOf(t, th, tok), "%s", tok)
	}
}

// TestParseBase24Palette covers a base24 scheme in the palette layout, light by its variant.
func TestParseBase24Palette(t *testing.T) {
	t.Parallel()

	th, name, system, err := ParseBase16("paper", fixture(t, "paper-light.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "Paper Light", name)
	assert.Equal(t, systemBase24, system)
	assert.Equal(t, theme.Light, th.Appearance)
	assert.Equal(t, "#4078F2", hexOf(t, th, theme.Accent))
}

// TestParseBase16Strict covers the strict decode. Each of these is an error:
//   - a key no scheme has, or a key twice.
//   - a value of the wrong type, or a second document.
//   - a palette key that is not a slot.
//   - a system that is not base16 or base24.
//   - a variant that is neither dark nor light.
//   - a missing slot or a bad color.
//
// Slots in lower case are taken, and with no variant the background against the text decides.
func TestParseBase16Strict(t *testing.T) {
	t.Parallel()

	for name, data := range map[string][]byte{
		"unknown key":   flatScheme("scheme: x\nshade: red\n"),
		"key twice":     flatScheme("scheme: x\nscheme: y\n"),
		"wrong type":    flatScheme("scheme: [x]\n"),
		"two documents": append(flatScheme("scheme: x\n"), []byte("---\nscheme: y\n")...),
		"palette key":   []byte("system: base16\npalette:\n  red: \"#ff0000\"\n"),
		"system":        flatScheme("system: base32\n"),
		"variant":       flatScheme("variant: dusk\n"),
		"missing slot":  []byte("scheme: x\nbase00: \"000000\"\n"),
		"bad color":     []byte(strings.Replace(string(flatScheme("")), "555555", "55555g", 1)),
	} {
		_, _, _, err := ParseBase16("bad", data)
		require.ErrorIs(t, err, theme.ErrInvalidTheme, name)
	}

	lower := []byte(strings.ReplaceAll(string(flatScheme("scheme: Gray\n")), "base0A", "base0a"))

	th, _, _, err := ParseBase16("gray", lower)
	require.NoError(t, err)
	assert.Equal(t, theme.Dark, th.Appearance, "a background darker than the text")

	th, _, _, err = ParseBase16("white", []byte(strings.Replace(string(lower), "000000", "ffffff", 1)))
	require.NoError(t, err)
	assert.Equal(t, theme.Light, th.Appearance, "a background lighter than the text")

	assert.True(t, looksBase16(lower))
	assert.False(t, looksBase16([]byte("background = 000000\n")))
}

// TestParseBase16Unquoted covers slots written without quotes, as older schemes write them.
// Even where a slot reads as a number, it keeps the digits it was written with.
func TestParseBase16Unquoted(t *testing.T) {
	t.Parallel()

	unquoted := strings.NewReplacer(`"`, "", "000000", "282828", "555555", "7e5000", "dddddd", "0d0d0d").
		Replace(string(flatScheme("scheme: Gray\n")))

	th, _, _, err := ParseBase16("gray", []byte(unquoted))
	require.NoError(t, err)
	assert.Equal(t, "#282828", hexOf(t, th, theme.Background))
	assert.Equal(t, "#7E5000", hexOf(t, th, theme.Text))
	assert.Equal(t, "#0D0D0D", hexOf(t, th, theme.Accent))
}

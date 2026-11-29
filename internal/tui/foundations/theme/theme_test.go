// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests with the home and XDG directories in a temporary directory, so a read
// of the home directory never touches the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestEncodeParseRoundTrip covers Encode and Parse round-tripping every built-in theme, the
// Terminal theme's ANSI and default colors among them.
func TestEncodeParseRoundTrip(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		parsed, err := Parse(th.ID, th.Encode())
		require.NoError(t, err, th.ID)
		assert.Equal(t, th, parsed, th.ID)
	}
}

// TestEncodeTerminal covers Encode writing the Terminal theme's colors by name, with the
// appearance auto.
func TestEncodeTerminal(t *testing.T) {
	t.Parallel()

	doc := string(Terminal().Encode())

	assert.Contains(t, doc, `appearance = "auto"`)
	assert.Contains(t, doc, `bg = "default"`+"\n")
	assert.Contains(t, doc, `accent = "cyan"`+"\n")
	assert.Contains(t, doc, `selection-bg = "bright-black"`+"\n")
	assert.NotContains(t, doc, "#", "no token has a fixed color")
}

// TestParseErrors covers Parse wrapping ErrInvalidTheme for malformed theme documents.
func TestParseErrors(t *testing.T) {
	t.Parallel()

	valid := string(builtins(t)[0].Encode())

	// tests maps each malformed case to a theme document derived from a valid one.
	tests := map[string]string{
		"not toml":       "name = = x",
		"bad appearance": strings.Replace(valid, `appearance = "dark"`, `appearance = "dim"`, 1),
		"missing token":  strings.Replace(valid, "bg = \"#0E1416\"\n", "", 1),
		"short hex":      strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E1"`, 1),
		"no hash":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "00E1416"`, 1),
		"not hex":        strings.Replace(valid, `bg = "#0E1416"`, `bg = "#0E14ZZ"`, 1),
		"unknown name":   strings.Replace(valid, `bg = "#0E1416"`, `bg = "bright-orange"`, 1),
		"unknown token":  valid + "sparkle = \"#FFFFFF\"\n",
	}

	for name, doc := range tests {
		_, err := Parse("broken", []byte(doc))
		require.ErrorIs(t, err, ErrInvalidTheme, name)
	}
}

// TestParseTerminalColors covers Parse reading ANSI color names and default in place of
// "#RRGGBB", and the appearance auto.
func TestParseTerminalColors(t *testing.T) {
	t.Parallel()

	doc := strings.NewReplacer(
		`appearance = "dark"`, `appearance = "auto"`,
		`bg = "#0E1416"`, `bg = "default"`,
		`accent = "#61E0EE"`, `accent = "bright-cyan"`,
	).Replace(string(builtins(t)[0].Encode()))

	th, err := Parse("mixed", []byte(doc))
	require.NoError(t, err)

	assert.Equal(t, Auto, th.Appearance)
	assert.Nil(t, th.Color(Background))
	assert.Equal(t, ansi.BrightCyan, th.Color(Accent))

	text, ok := th.RGB(Text)
	assert.True(t, ok, "a theme can mix fixed and terminal colors")
	assert.Equal(t, "#E6F3F5", Hex(text))
}

// TestHasColors covers telling gofi TOML with a colors table apart from TOML without one, from
// TOML whose colors are not text, and from a file that is not TOML.
func TestHasColors(t *testing.T) {
	t.Parallel()

	// tests lists each document with whether it holds gofi colors.
	tests := []struct {
		// name names the case.
		name string
		// data is the document.
		data []byte
		// want reports whether the document holds gofi colors.
		want bool
	}{
		{name: "built-in theme", data: builtins(t)[0].Encode(), want: true},
		{name: "no colors table", data: []byte("name = \"Bare\"\nappearance = \"dark\"\n"), want: false},
		{name: "empty colors table", data: []byte("name = \"Empty\"\n[colors]\n"), want: false},
		{name: "colors not text", data: []byte("[colors]\nbg = 1\n"), want: false},
		{name: "not TOML", data: []byte("background = #1d2021\npalette = 0=#282828\n"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, HasColors(tt.data))
		})
	}
}

// TestRGB covers RGB returning the fixed color of a token and reporting none for the terminal's
// colors, which have no values to check.
func TestRGB(t *testing.T) {
	t.Parallel()

	gofi := builtins(t)[0]

	// tests lists each theme and token with the fixed color RGB returns, if any.
	tests := []struct {
		// th is the theme.
		th *Theme
		// name names the case.
		name string
		// tok is the token.
		tok Token
		// want is the fixed color.
		want color.RGBA
		// ok reports whether the token has a fixed color.
		ok bool
	}{
		{name: "fixed", th: gofi, tok: Accent, want: color.RGBA{R: 0x61, G: 0xE0, B: 0xEE, A: 0xFF}, ok: true},
		{name: "ansi", th: Terminal(), tok: Accent, want: color.RGBA{}, ok: false},
		{name: "default", th: Terminal(), tok: Background, want: color.RGBA{}, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := tt.th.RGB(tt.tok)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestAppearance covers Appearance names and ParseAppearance reading each of them back.
// ParseAppearance rejects an unknown name.
func TestAppearance(t *testing.T) {
	t.Parallel()

	for _, appearance := range []Appearance{Dark, Light, Auto} {
		parsed, err := ParseAppearance(appearance.String())
		require.NoError(t, err)
		assert.Equal(t, appearance, parsed)
	}

	assert.Equal(t, "dark", Dark.String())
	assert.Equal(t, "light", Light.String())
	assert.Equal(t, "auto", Auto.String())
	assert.Equal(t, "unknown", Appearance(0).String())

	_, err := ParseAppearance("dim")
	require.ErrorIs(t, err, ErrInvalidTheme)
}

// TestSwatches covers the colors the theme picker shows a theme by: a theme's background,
// surface, accent, second accent and text colors. The Terminal theme's background is the
// terminal's default, so it shows black, red, green, blue and white from the terminal's palette
// instead. The Settings › Appearance board shows them that way. A parsed copy of the Terminal
// theme shows the same.
func TestSwatches(t *testing.T) {
	t.Parallel()

	for _, th := range builtins(t) {
		if th.ID == terminalID {
			continue
		}

		want := []color.Color{
			th.Color(Background), th.Color(Surface), th.Color(Accent), th.Color(AccentAlt), th.Color(Text),
		}
		assert.Equal(t, want, th.Swatches(), th.ID)
	}

	sample := []color.Color{ansi.Black, ansi.Red, ansi.Green, ansi.Blue, ansi.White}

	assert.Equal(t, sample, Terminal().Swatches())

	parsed, err := Parse(terminalID, Terminal().Encode())
	require.NoError(t, err)
	assert.Equal(t, sample, parsed.Swatches())
}

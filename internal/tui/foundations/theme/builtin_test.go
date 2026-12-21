// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pickerRow is one row of the theme picker on the Settings › Appearance board.
type pickerRow struct {
	// name is the theme name.
	name string
	// appearance is the appearance the row shows, which is dark, light, or auto.
	appearance string
}

// boardPickerRows are the theme picker rows of the Settings › Appearance board from top to bottom.
// The board shows a selection of the built-in themes, starting with the first three.
var boardPickerRows = []pickerRow{
	{name: "gofi Dark", appearance: "dark"},
	{name: "gofi Light", appearance: "light"},
	{name: "Terminal (ANSI)", appearance: "auto"},
	{name: "Catppuccin Mocha", appearance: "dark"},
	{name: "Catppuccin Latte", appearance: "light"},
	{name: "Tokyo Night", appearance: "dark"},
	{name: "Gruvbox Dark", appearance: "dark"},
	{name: "Nord", appearance: "dark"},
	{name: "Dracula", appearance: "dark"},
}

// TestBuiltinThemes covers the size of the built-in theme set, the gofi dark default first, the
// last theme, a known color, and unique IDs.
func TestBuiltinThemes(t *testing.T) {
	t.Parallel()

	themes := builtins(t)
	require.Len(t, themes, 25, "24 generated themes and the Terminal theme")
	assert.Equal(t, "gofi-dark", themes[0].ID, "the logo palette is the default")
	assert.Equal(t, "gofi Dark", themes[0].Name)
	assert.Equal(t, Dark, themes[0].Appearance)
	assert.Equal(t, "one-light", themes[len(themes)-1].ID)

	bg, ok := themes[0].RGB(Background)
	require.True(t, ok)
	assert.Equal(t, "#0E1416", Hex(bg))

	seen := map[string]bool{}
	for _, th := range themes {
		assert.False(t, seen[th.ID], "duplicate %s", th.ID)
		seen[th.ID] = true
	}
}

// TestBuiltinFollowsAppearanceBoard covers Builtin listing the themes in the order the theme picker
// on the Settings › Appearance board shows them, with the same names and appearances.
//
// The Terminal theme comes third, right after gofi Light, with an auto appearance. The board shows
// a selection of the themes, so its rows must appear in Builtin in order. Its first three rows must
// be the first three themes that Builtin lists.
func TestBuiltinFollowsAppearanceBoard(t *testing.T) {
	t.Parallel()

	rows := boardPickerRows

	themes := builtins(t)
	listed := make([]pickerRow, 0, len(themes))

	for _, th := range themes {
		listed = append(listed, pickerRow{name: th.Name, appearance: th.Appearance.String()})
	}

	assert.Equal(t, rows[:3], listed[:3], "the board's first rows are the first themes")
	assert.Equal(t, terminalID, themes[2].ID)

	next := 0

	for _, entry := range listed {
		if next < len(rows) && entry == rows[next] {
			next++
		}
	}

	assert.Equal(t, len(rows), next, "Builtin lists every board row, in board order")
}

// TestResolve covers Resolve picking the variant of a family for an appearance and keeping
// dark-only families dark. A theme's own ID, such as the Terminal theme's, resolves to that theme
// whatever the appearance. An unknown name is rejected with errUnknownTheme.
func TestResolve(t *testing.T) {
	t.Parallel()

	themes := builtins(t)

	// tests lists each ui.theme value with the requested appearance and the ID of the theme that
	// Resolve picks.
	tests := []struct {
		name       string
		want       string
		appearance Appearance
	}{
		{name: "gofi", appearance: Dark, want: "gofi-dark"},
		{name: "gofi", appearance: Light, want: "gofi-light"},
		{name: "catppuccin", appearance: Light, want: "catppuccin-latte"},
		// A family with no light variant resolves to its dark one.
		{name: "nord", appearance: Light, want: "nord"},
		{name: "rose-pine-moon", appearance: Light, want: "rose-pine-moon"},
		{name: terminalID, appearance: Dark, want: terminalID},
		{name: terminalID, appearance: Light, want: terminalID},
	}

	for _, tt := range tests {
		got, err := Resolve(themes, tt.name, tt.appearance)
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.want, got.ID, "%s %s", tt.name, tt.appearance)
	}

	_, err := Resolve(themes, "vaporwave", Dark)
	require.ErrorIs(t, err, errUnknownTheme)
}

// TestFamiliesReferenceBuiltins covers the dark variant of each family being a dark built-in theme, and its
// light variant, when it has one.
func TestFamiliesReferenceBuiltins(t *testing.T) {
	t.Parallel()

	ids := map[string]Appearance{}
	for _, th := range builtins(t) {
		ids[th.ID] = th.Appearance
	}

	for _, family := range Families() {
		assert.Equal(t, Dark, ids[family.Dark], "%s dark variant", family.ID)

		if family.Light != "" {
			assert.Equal(t, Light, ids[family.Light], "%s light variant", family.ID)
		}
	}
}

// drawnPair is a foreground token and the background token the TUI draws it on.
type drawnPair struct {
	// fg is the text or glyph token.
	fg Token
	// bg is the background token.
	bg Token
}

// TestTerminalTheme covers the Terminal theme's identity and its color for every token. That is the
// terminal's default for the text and the backgrounds, and an ANSI color for the rest.
func TestTerminalTheme(t *testing.T) {
	t.Parallel()

	th := Terminal()
	assert.Equal(t, terminalID, th.ID)
	assert.Equal(t, "Terminal (ANSI)", th.Name)
	assert.Equal(t, Auto, th.Appearance)
	assert.Len(t, th.colors, len(Tokens()), "no token beyond the design's")

	// tests lists every token with the color the Terminal theme gives it, or nil for the default.
	tests := []struct {
		// want is the token's color.
		want color.Color
		// tok is the token.
		tok Token
	}{
		{tok: Background, want: nil},
		{tok: Surface, want: nil},
		{tok: SurfaceAlt, want: nil},
		{tok: Border, want: ansi.BrightBlack},
		{tok: BorderFocus, want: ansi.Cyan},
		{tok: Text, want: nil},
		{tok: TextMuted, want: nil},
		{tok: TextDim, want: ansi.BrightBlack},
		{tok: Accent, want: ansi.Cyan},
		{tok: AccentAlt, want: ansi.Magenta},
		{tok: AccentFg, want: ansi.Black},
		{tok: SelectionBg, want: ansi.BrightBlack},
		{tok: SelectionFg, want: ansi.BrightWhite},
		{tok: Playing, want: ansi.Magenta},
		{tok: Success, want: ansi.Green},
		{tok: Warning, want: ansi.Yellow},
		{tok: Error, want: ansi.Red},
		{tok: ProgressFill, want: ansi.Cyan},
		{tok: ProgressTrack, want: ansi.BrightBlack},
		{tok: ArtPlaceholder, want: ansi.BrightBlack},
	}

	require.Len(t, tests, len(Tokens()), "the table lists every token")

	for _, tt := range tests {
		t.Run(string(tt.tok), func(t *testing.T) {
			t.Parallel()

			got, present := th.colors[tt.tok]
			require.True(t, present, "the theme sets %s", tt.tok)
			assert.Equal(t, tt.want, got)

			_, fixedColor := th.RGB(tt.tok)
			assert.False(t, fixedColor, "the terminal sets every color")
		})
	}
}

// TestTerminalPairsStayReadable covers each pair of colors the TUI draws with the Terminal theme,
// in place of the contrast policy the terminal's own colors cannot be checked against.
//
// On the default background, text never takes black, white, or bright white, which fade into a dark
// or a light terminal. On an ANSI background, text takes a different ANSI color and never the
// default foreground. The default foreground is light on a dark terminal and dark on a light one.
func TestTerminalPairsStayReadable(t *testing.T) {
	t.Parallel()

	th := Terminal()
	fading := []color.Color{ansi.Black, ansi.White, ansi.BrightWhite}

	backgrounds := []Token{Background, Surface, SurfaceAlt}
	foregrounds := []Token{
		Text, TextMuted, TextDim, Border, BorderFocus, Accent, AccentAlt, Playing,
		Success, Warning, Error, ProgressFill, ProgressTrack,
	}

	// tests lists each foreground token with a background token the TUI draws it on. Every text and
	// glyph token comes on each plain background, and then the pairs drawn on a highlight.
	tests := make([]drawnPair, 0, len(backgrounds)*len(foregrounds)+5)

	for _, bg := range backgrounds {
		for _, fg := range foregrounds {
			tests = append(tests, drawnPair{fg: fg, bg: bg})
		}
	}

	tests = append(tests,
		drawnPair{fg: SelectionFg, bg: SelectionBg},
		// The sidebar marks the cursor row with the accent.
		drawnPair{fg: Accent, bg: SelectionBg},
		// Buttons draw their label on the accent.
		drawnPair{fg: AccentFg, bg: Accent},
		// The cover art tile and the cursor row stand out from the window.
		drawnPair{fg: ArtPlaceholder, bg: Background},
		drawnPair{fg: SelectionBg, bg: Background},
	)

	for _, tt := range tests {
		t.Run(string(tt.fg)+" on "+string(tt.bg), func(t *testing.T) {
			t.Parallel()

			fg, bg := th.Color(tt.fg), th.Color(tt.bg)

			if bg == nil {
				assert.NotContains(t, fading, fg, "%s fades into a dark or a light terminal", tt.fg)

				if tt.fg == ArtPlaceholder || tt.fg == SelectionBg {
					assert.NotNil(t, fg, "%s differs from the window", tt.fg)
				}

				return
			}

			require.NotNil(t, fg, "the default foreground clashes with a fixed background")
			assert.NotEqual(t, bg, fg)
		})
	}
}

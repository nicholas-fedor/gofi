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

// drawnPair is a foreground token the TUI draws on a background token.
type drawnPair struct {
	// fg is the text or glyph token.
	fg Token
	// bg is the background token.
	bg Token
}

// TestTerminalTheme covers the Terminal theme's identity and its color for every token: the
// terminal's default for the text and the backgrounds, and an ANSI color for the rest.
func TestTerminalTheme(t *testing.T) {
	t.Parallel()

	th := terminal()
	assert.Equal(t, TerminalID, th.ID)
	assert.Equal(t, "Terminal (ANSI)", th.Name)
	assert.Equal(t, Auto, th.Appearance)
	assert.Len(t, th.colors, len(Tokens()), "no token beyond the design's")

	// tests lists every token with the color the Terminal theme gives it, nil for the default.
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

// TestTerminalPairsStayReadable covers each pair of colors the TUI draws with the Terminal
// theme, in place of the contrast policy the terminal's own colors cannot be checked against.
// On the default background, text never takes black, white or bright white. Those fade into a
// dark or a light terminal. On an ANSI background, text takes a different ANSI color and never
// the default foreground. The default foreground is light on a dark terminal and dark on a
// light one.
func TestTerminalPairsStayReadable(t *testing.T) {
	t.Parallel()

	th := terminal()
	fading := []color.Color{ansi.Black, ansi.White, ansi.BrightWhite}

	backgrounds := []Token{Background, Surface, SurfaceAlt}
	foregrounds := []Token{
		Text, TextMuted, TextDim, Border, BorderFocus, Accent, AccentAlt, Playing,
		Success, Warning, Error, ProgressFill, ProgressTrack,
	}

	// tests lists each foreground token the TUI draws on a background token: every text and
	// glyph token on each plain background, then the pairs drawn on a highlight.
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

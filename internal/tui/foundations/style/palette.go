// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"image/color"

	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Palette holds the cell styles the TUI draws with. Every style comes from a semantic token, and
// a change of theme restyles everything.
type Palette struct {
	// Theme is the theme the styles come from, which Style takes other token pairs from.
	Theme *theme.Theme
	// Base is the window background.
	Base canvas.Style
	// Text is body text.
	Text canvas.Style
	// Title is the track title.
	Title canvas.Style
	// Muted is secondary text.
	Muted canvas.Style
	// MutedBold is bold secondary text.
	MutedBold canvas.Style
	// Dim is tertiary text.
	Dim canvas.Style
	// DimBold is bold tertiary text.
	DimBold canvas.Style
	// Accent marks active controls.
	Accent canvas.Style
	// AccentBold is the bold accent, used for the app name.
	AccentBold canvas.Style
	// Border draws rules.
	Border canvas.Style
	// Success marks the source dot.
	Success canvas.Style
	// Fill is the played part of the progress bar.
	Fill canvas.Style
	// Track is the unplayed part of the progress bar and unlit volume steps.
	Track canvas.Style
	// Cursor highlights the cursor row of the queue.
	Cursor canvas.Style
	// CursorBold is the title on the cursor row.
	CursorBold canvas.Style
	// Art is the cover art placeholder.
	Art canvas.Style
	// Blurred draws every panel without its focus colors, for the main panel while another
	// panel has focus.
	Blurred bool
}

// New builds the styles for a theme on the theme background. Every cell is painted with a
// theme background, which makes a light theme light on a dark terminal too. The colors go into
// the styles as the theme gives them, the ANSI colors and nil defaults of the Terminal theme
// included. The canvas draws those with the basic SGR codes.
//
// Parameters:
//   - th: the theme to take the colors from.
//
// Returns:
//   - Palette: the styles of the theme.
func New(th *theme.Theme) Palette {
	return On(th, theme.Background)
}

// On builds the styles for a theme with every cell on one background color, such as the surface
// of the player area.
//
// Parameters:
//   - th: the theme to take the colors from.
//   - background: the background token of every style.
//
// Returns:
//   - Palette: the styles of the theme on that background.
func On(th *theme.Theme, background theme.Token) Palette {
	bg := th.Color(background)

	styled := func(tok theme.Token, bold bool) canvas.Style {
		return canvas.Style{FG: th.Color(tok), BG: bg, Bold: bold, Italic: false, Underline: false}
	}

	selected := func(bold bool) canvas.Style {
		return canvas.Style{
			FG:        th.Color(theme.SelectionFg),
			BG:        th.Color(theme.SelectionBg),
			Bold:      bold,
			Italic:    false,
			Underline: false,
		}
	}

	return Palette{
		Theme:      th,
		Base:       styled(theme.Text, false),
		Text:       styled(theme.Text, false),
		Title:      styled(theme.Text, true),
		Muted:      styled(theme.TextMuted, false),
		MutedBold:  styled(theme.TextMuted, true),
		Dim:        styled(theme.TextDim, false),
		DimBold:    styled(theme.TextDim, true),
		Accent:     styled(theme.Accent, false),
		AccentBold: styled(theme.Accent, true),
		Border:     styled(theme.Border, false),
		Success:    styled(theme.Success, false),
		Fill:       styled(theme.ProgressFill, false),
		Track:      styled(theme.ProgressTrack, false),
		Cursor:     selected(false),
		CursorBold: selected(true),
		Art: canvas.Style{
			FG:        nil,
			BG:        th.Color(theme.ArtPlaceholder),
			Bold:      false,
			Italic:    false,
			Underline: false,
		},
		Blurred: false,
	}
}

// CaretColor returns the color of the terminal's cursor at a caret, the accent. A terminal sets
// its cursor to a color it is given, never to one of its own palette's colors, so where the
// accent is one of them, as in the Terminal theme, the cursor keeps the terminal's own color.
//
// Returns:
//   - [color.Color]: the accent, or nil for the terminal's own cursor color.
func (pal *Palette) CaretColor() color.Color {
	accent := pal.Theme.Color(theme.Accent)

	switch accent.(type) {
	case ansi.BasicColor, ansi.IndexedColor:
		return nil
	default:
		return accent
	}
}

// Dimmer returns the restyle that dims the screen behind the help overlay and an open dialog, as
// their boards show it. Text in any theme color turns to the dim color, and the highlighted
// backgrounds of the cursor row and accent controls turn to surface-alt. The plain backgrounds
// keep their colors, and so do colors from outside the theme, such as cover art. A theme color
// can be nil, which is the terminal's default. Text in the Terminal theme's default foreground
// then dims too. Under a theme without a default color, a nil foreground stays as it is. The art
// placeholder and the note drawn on it keep their background. They keep it even under a theme
// whose art placeholder shares the cursor row's color, as the Terminal theme's bright black does.
//
// Returns:
//   - func(canvas.Style) canvas.Style: the dimmed style of a cell, given its style.
func (pal *Palette) Dimmer() func(canvas.Style) canvas.Style {
	th := pal.Theme
	tokens := theme.Tokens()
	themed := make(map[color.Color]bool, len(tokens))

	for _, tok := range tokens {
		themed[th.Color(tok)] = true
	}

	lit := map[color.Color]bool{th.Color(theme.SelectionBg): true, th.Color(theme.Accent): true}
	dim, alt, art := th.Color(theme.TextDim), th.Color(theme.SurfaceAlt), th.Color(theme.ArtPlaceholder)

	return func(paint canvas.Style) canvas.Style {
		// The art placeholder has no text. The dim note glyph is the one thing drawn on it.
		placeholder := paint.BG == art && (paint.FG == nil || paint.FG == dim)

		if themed[paint.FG] {
			paint.FG = dim
		}

		if paint.BG != nil && lit[paint.BG] && !placeholder {
			paint.BG = alt
		}

		return paint
	}
}

// Lift returns how a cell looks while the pointer is over its row, tab or button, a step lighter.
// A cell on the background takes the surface, and one on the surface takes surface-alt. The text
// of a cell on surface-alt, a button's, takes the accent. A cell on any other background, such as
// the cursor row or a chosen pill, keeps its look.
//
// Parameters:
//   - paint: the cell's style.
//
// Returns:
//   - canvas.Style: the lifted style.
func (pal *Palette) Lift(paint canvas.Style) canvas.Style {
	th := pal.Theme

	switch paint.BG {
	case th.Color(theme.Background):
		paint.BG = th.Color(theme.Surface)
	case th.Color(theme.Surface):
		paint.BG = th.Color(theme.SurfaceAlt)
	case th.Color(theme.SurfaceAlt):
		paint.FG = th.Color(theme.Accent)
	default:
		// The cursor row, the accent and every other background keep their look.
	}

	return paint
}

// Style returns the style of text in one token's color on another token's background, from the
// palette's theme.
//
// Parameters:
//   - fg: the text color token.
//   - bg: the background color token.
//   - bold: whether the text is bold.
//
// Returns:
//   - canvas.Style: the cell style.
func (pal *Palette) Style(fg, bg theme.Token, bold bool) canvas.Style {
	return canvas.Style{
		FG:        pal.Theme.Color(fg),
		BG:        pal.Theme.Color(bg),
		Bold:      bold,
		Italic:    false,
		Underline: false,
	}
}

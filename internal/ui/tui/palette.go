// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// palette holds the cell styles the TUI draws with. Every style comes from a semantic token, so
// a theme change restyles everything.
type palette struct {
	// theme is the theme the styles come from, used by style for other token pairs.
	theme *theme.Theme
	// base is the window background.
	base canvas.Style
	// text is body text.
	text canvas.Style
	// title is the track title.
	title canvas.Style
	// muted is secondary text.
	muted canvas.Style
	// mutedBold is bold secondary text.
	mutedBold canvas.Style
	// dim is tertiary text.
	dim canvas.Style
	// dimBold is bold tertiary text.
	dimBold canvas.Style
	// accent marks active controls.
	accent canvas.Style
	// accentBold is the bold accent, used for the app name.
	accentBold canvas.Style
	// border draws rules.
	border canvas.Style
	// success marks the source dot.
	success canvas.Style
	// fill is the played part of the progress bar.
	fill canvas.Style
	// track is the unplayed part of the progress bar and unlit volume steps.
	track canvas.Style
	// cursor highlights the cursor row of the queue.
	cursor canvas.Style
	// cursorBold is the title on the cursor row.
	cursorBold canvas.Style
	// art is the cover art placeholder.
	art canvas.Style
	// blurred draws every panel without its focus colors, for the main panel while another
	// panel has focus.
	blurred bool
}

// newPalette builds the styles for th on the theme background. Every cell is painted with a
// theme background, so a light theme stays light on a dark terminal. The colors go into the
// styles as the theme gives them, so the Terminal theme's ANSI colors and nil defaults reach the
// canvas, which draws them with the basic SGR codes.
//
// Parameters:
//   - th: the theme to take the colors from.
//
// Returns:
//   - palette: the styles of th.
func newPalette(th *theme.Theme) palette {
	return paletteOn(th, theme.Background)
}

// paletteOn builds the styles for th with every cell on the bg color, such as the surface of
// the player area.
//
// Parameters:
//   - th: the theme to take the colors from.
//   - background: the background token of every style.
//
// Returns:
//   - palette: the styles of th on background.
func paletteOn(th *theme.Theme, background theme.Token) palette {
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

	return palette{
		theme:      th,
		base:       styled(theme.Text, false),
		text:       styled(theme.Text, false),
		title:      styled(theme.Text, true),
		muted:      styled(theme.TextMuted, false),
		mutedBold:  styled(theme.TextMuted, true),
		dim:        styled(theme.TextDim, false),
		dimBold:    styled(theme.TextDim, true),
		accent:     styled(theme.Accent, false),
		accentBold: styled(theme.Accent, true),
		border:     styled(theme.Border, false),
		success:    styled(theme.Success, false),
		fill:       styled(theme.ProgressFill, false),
		track:      styled(theme.ProgressTrack, false),
		cursor:     selected(false),
		cursorBold: selected(true),
		art: canvas.Style{
			FG:        nil,
			BG:        th.Color(theme.ArtPlaceholder),
			Bold:      false,
			Italic:    false,
			Underline: false,
		},
		blurred: false,
	}
}

// style returns fg text on a bg background from the palette's theme.
//
// Parameters:
//   - fg: the text color token.
//   - bg: the background color token.
//   - bold: whether the text is bold.
//
// Returns:
//   - canvas.Style: the cell style.
func (pal *palette) style(fg, bg theme.Token, bold bool) canvas.Style {
	return canvas.Style{
		FG:        pal.theme.Color(fg),
		BG:        pal.theme.Color(bg),
		Bold:      bold,
		Italic:    false,
		Underline: false,
	}
}

// repaint picks the theme for the setting and appearance. While the theme editor is open, the
// screen paints in the theme it edits instead.
func (m *Model) repaint() {
	if editor, ok := m.view.dialog.(*themeEditor); ok {
		m.palette = newPalette(editor.draft)

		return
	}

	appearance := m.detected

	switch m.opts.Appearance {
	case appearanceDark:
		appearance = theme.Dark
	case appearanceLight:
		appearance = theme.Light
	default:
		// Auto follows the detected terminal appearance.
	}

	chosen, err := theme.Resolve(m.opts.Themes, m.opts.Theme, appearance)
	if err != nil {
		m.log.Warn().Err(err).Msg("using the gofi theme")

		chosen, err = theme.Resolve(m.opts.Themes, fallbackTheme, appearance)
		if err != nil {
			return
		}
	}

	m.palette = newPalette(chosen)
}

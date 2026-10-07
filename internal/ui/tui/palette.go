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
}

// newPalette builds the styles for th. Every cell is painted with the theme background, so a
// light theme stays light on a dark terminal.
//
// Parameters:
//   - th: the theme to take the colors from.
//
// Returns:
//   - palette: the styles of th.
func newPalette(th *theme.Theme) palette {
	bg := th.Color(theme.Background)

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
	}
}

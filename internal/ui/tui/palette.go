// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// palette holds the cell styles the TUI draws with. Every style comes from a semantic token, so
// a theme change restyles everything.
type palette struct {
	base       canvas.Style
	text       canvas.Style
	title      canvas.Style
	muted      canvas.Style
	mutedBold  canvas.Style
	dim        canvas.Style
	dimBold    canvas.Style
	accent     canvas.Style
	accentBold canvas.Style
	border     canvas.Style
	success    canvas.Style
	fill       canvas.Style
	track      canvas.Style
	cursor     canvas.Style
	cursorBold canvas.Style
	art        canvas.Style
}

// newPalette builds the styles for t. Every cell is painted with the theme background, so a
// light theme stays light on a dark terminal.
func newPalette(t *theme.Theme) palette {
	bg := t.Color(theme.Background)

	styled := func(tok theme.Token, bold bool) canvas.Style {
		return canvas.Style{FG: t.Color(tok), BG: bg, Bold: bold}
	}

	selected := func(bold bool) canvas.Style {
		return canvas.Style{
			FG:   t.Color(theme.SelectionFg),
			BG:   t.Color(theme.SelectionBg),
			Bold: bold,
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
		art:        canvas.Style{BG: t.Color(theme.ArtPlaceholder)},
	}
}

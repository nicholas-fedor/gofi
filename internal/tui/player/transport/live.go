// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Live player copy, from the 120x36 Radio board and the player bar states.
const (
	// LiveBadge marks a live stream in place of the progress bar, which a stream has no length
	// for.
	LiveBadge = " ● LIVE "
	// liveBadgeShort is the badge where the full badge does not fit.
	liveBadgeShort = " LIVE "
	// ListeningSuffix follows how long the stream has played, as in 1:12:04 listening.
	ListeningSuffix = " listening"
	// reconnectingText takes the listening time's place while a station whose connection
	// dropped redials.
	reconnectingText = style.GlyphLoading + " reconnecting"
	// reconnectingShort is the reconnecting mark alone, where the full text does not fit.
	reconnectingShort = style.GlyphLoading
)

// drawLiveTimes draws a live stream's times beside the controls of the lowest player, which has
// no row for the badge. On the left it draws how long the stream has played, as a track's
// elapsed time. While the stream opens or redials, the loading or the reconnecting mark shows
// there instead. On the right it draws the LIVE badge in place of the length a stream does not
// have. Each shows only when it leaves a blank cell beside the controls.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - col: the first column of the time.
//   - end: the column just right of the badge.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawLiveTimes(cv *canvas.Canvas, tr Transport, col, end int, st *playback.State, pal *style.Palette) {
	texts, paint := LiveTimes(st, pal, format.Clock(st.Position))

	for _, text := range texts {
		if col+canvas.Width(text) < tr.ShuffleCol() {
			cv.Text(col, tr.Row, text, paint, -1)

			break
		}
	}

	drawRightOf(cv, tr.End(st.Repeat), end, tr.Row, []string{LiveBadge, liveBadgeShort}, LiveBadgeStyle(pal))
}

// LiveTimes returns the texts that show how long a live stream has played, longest first, with
// their style.
//
// While the stream redials, they are the reconnecting mark in the accent. Otherwise they are the
// elapsed time's texts, which show the loading mark while the stream opens.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how long the stream has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func LiveTimes(st *playback.State, pal *style.Palette, times ...string) ([]string, canvas.Style) {
	if st.Reconnecting {
		return []string{reconnectingText, reconnectingShort}, pal.Accent
	}

	return ElapsedTexts(st, pal, times...)
}

// LiveBadgeStyle returns the style of the LIVE badge, the accent's button colors.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: bold accent foreground text on the accent.
func LiveBadgeStyle(pal *style.Palette) canvas.Style {
	return pal.Style(theme.AccentFg, theme.Accent, true)
}

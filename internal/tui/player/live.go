// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Live player copy, from the 120x36 Radio board and the player bar states.
const (
	// liveBadge marks a live stream in place of the progress bar, which a stream has no length
	// for.
	liveBadge = " ● LIVE "
	// liveBadgeShort is the badge where the full badge does not fit.
	liveBadgeShort = " LIVE "
	// listeningSuffix follows how long the stream has played, as in 1:12:04 listening.
	listeningSuffix = " listening"
	// reconnectingText takes the listening time's place while a station whose connection
	// dropped redials.
	reconnectingText = style.GlyphLoading + " reconnecting"
	// reconnectingShort is the reconnecting mark alone, where the full text does not fit.
	reconnectingShort = style.GlyphLoading
)

// liveStream returns what to show about the current entry's live stream: what the stream said
// about itself, with the codec and bitrate its queue item carries while the stream has said
// neither.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - audio.Live: the stream's details.
//   - bool: whether a radio station is current.
func liveStream(st *playback.State) (audio.Live, bool) {
	item, ok := Station(st)
	if !ok {
		return audio.Live{}, false
	}

	stream := st.Stream
	if stream.Format == (audio.Format{}) {
		stream.Format = item.Format
	}

	return stream, true
}

// drawLiveRow draws the row of a live stream that takes the progress row's place. It shows the
// LIVE badge and how long the stream has played. The stream's format follows, right-aligned at
// the end of the span, when it fits after them. The time drops its listening suffix first when
// space runs out.
// While the stream opens or redials, the time gives way to the loading or the reconnecting mark
// in the accent.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state, whose position is how long the stream has played.
//   - pal: the styles to draw with.
func drawLiveRow(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	end := col + width
	if col+canvas.Width(liveBadge) > end {
		return
	}

	used := col + cv.Text(col, row, liveBadge, liveBadgeStyle(pal), -1)

	// One blank cell keeps the time off the badge.
	at := used + 1
	elapsed := format.Clock(st.Position)
	texts, paint := liveTimes(st, pal, elapsed+listeningSuffix, elapsed)

	for _, text := range texts {
		if at+canvas.Width(text) <= end {
			used = at + cv.Text(at, row, text, paint, -1)

			break
		}
	}

	stream, _ := liveStream(st)
	encoding := caption.StreamEncoding(&stream)

	if start := end - canvas.Width(encoding); encoding != "" && start >= used+gutter {
		cv.Text(start, row, encoding, pal.Dim, -1)
	}
}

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
	texts, paint := liveTimes(st, pal, format.Clock(st.Position))

	for _, text := range texts {
		if col+canvas.Width(text) < tr.shuffleCol() {
			cv.Text(col, tr.Row, text, paint, -1)

			break
		}
	}

	drawRightOf(cv, tr.end(st.Repeat), end, tr.Row, []string{liveBadge, liveBadgeShort}, liveBadgeStyle(pal))
}

// DrawLiveDescription draws the current station's description while a station plays. It goes
// right-aligned to end, in the space the next track's rows take when the player shows them.
// Text that runs out of room is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - start: the leftmost column the description may use.
//   - end: the column just right of the description.
//   - row: the row to draw on.
//   - st: the playback state.
//   - pal: the styles to draw with.
func DrawLiveDescription(cv *canvas.Canvas, start, end, row int, st *playback.State, pal *style.Palette) {
	stream, ok := liveStream(st)
	if !ok || end <= start {
		return
	}

	text := canvas.Fit(stream.Description, end-start)
	cv.Text(end-canvas.Width(text), row, text, pal.Dim, -1)
}

// liveTimes returns the texts that show how long a live stream has played, longest first, with
// their style. While the stream redials, they are the reconnecting mark in the accent.
// Otherwise they are the elapsed time's texts, which show the loading mark while the stream
// opens.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how long the stream has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func liveTimes(st *playback.State, pal *style.Palette, times ...string) ([]string, canvas.Style) {
	if st.Reconnecting {
		return []string{reconnectingText, reconnectingShort}, pal.Accent
	}

	return elapsedTexts(st, pal, times...)
}

// liveBadgeStyle returns the style of the LIVE badge, the accent's button colors.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - canvas.Style: bold accent foreground text on the accent.
func liveBadgeStyle(pal *style.Palette) canvas.Style {
	return pal.Style(theme.AccentFg, theme.Accent, true)
}

// Station returns the current entry's item, as the queue holds it, when it plays a radio station.
// The item has the station's name in its title rather than what its stream says is on air.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - queue.Item: the station's item, or the zero item.
//   - bool: whether a radio station is current.
func Station(st *playback.State) (queue.Item, bool) {
	item, ok := st.CurrentItem()
	if !ok || !stations.IsStation(&item) {
		return queue.Item{}, false
	}

	return item, true
}

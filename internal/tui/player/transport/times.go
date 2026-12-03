// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// EndTime is what the time at the end of a player's progress shows. A click on it turns it to the
// other.
type EndTime int

// What the time at the end of a player's progress shows.
const (
	// EndLength shows the length of what plays, as 6:05.
	EndLength EndTime = iota
	// EndLeft shows the time left, after a minus sign, as -3:58.
	EndLeft
)

// leftSign starts the time left.
const leftSign = "-"

// Toggled returns what the time at the end shows after a click on it.
//
// Returns:
//   - EndTime: the other.
func (e EndTime) Toggled() EndTime {
	if e == EndLeft {
		return EndLength
	}

	return EndLeft
}

// DrawTimes draws the elapsed time left of the controls and the total time ending just before
// column end, each only when it leaves a blank cell beside the controls.
//
// A radio station shows the LIVE badge in the total time's place. While the track opens, the
// loading mark takes the elapsed time's place, in the accent. Where the text does not fit, the
// mark shows alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - tr: where the controls go.
//   - col: the first column of the elapsed time.
//   - end: the column just right of the total time.
//   - st: the playback state to show.
//   - shown: what the time at the end shows.
//   - pal: the styles to draw with.
func DrawTimes(
	cv *canvas.Canvas, tr Transport, col, end int, st *playback.State, shown EndTime, pal *style.Palette,
) {
	if _, ok := st.NowPlaying(); !ok {
		return
	}

	if _, live := stations.Current(st); live {
		drawLiveTimes(cv, tr, col, end, st, pal)

		return
	}

	texts, paint := ElapsedTexts(st, pal, format.Clock(st.Position))
	if elapsed := style.FirstFit(texts, tr.ShuffleCol()-col); col+canvas.Width(elapsed) < tr.ShuffleCol() {
		cv.Text(col, tr.Row, elapsed, paint, -1)
	}

	width := drawRightOf(cv, tr.End(st.Repeat), end, tr.Row, []string{EndText(st, shown)}, pal.Muted)
	if width > 0 && st.Duration > 0 {
		cv.Mark(end-width, tr.Row, width, 1, EndZone{})
	}
}

// EndText returns the time at the end of a player's progress: the length, or the time left after
// a minus sign. An entry of no known length shows its length, 0:00, either way.
//
// Parameters:
//   - st: the playback state.
//   - shown: what the time at the end shows.
//
// Returns:
//   - string: the time.
func EndText(st *playback.State, shown EndTime) string {
	if shown == EndLeft && st.Duration > 0 {
		return leftSign + format.Clock(max(st.Duration-st.Position, 0))
	}

	return format.Clock(st.Duration)
}

// ElapsedTexts returns the texts that show how far the current entry has played, longest first,
// with their style.
//
// While the entry opens, they are the loading mark in the accent. Otherwise they are the times,
// muted.
//
// Parameters:
//   - st: the playback state.
//   - pal: the styles to draw with.
//   - times: how far the entry has played, longest form first.
//
// Returns:
//   - []string: the texts to try in turn.
//   - canvas.Style: the style to draw them in.
func ElapsedTexts(st *playback.State, pal *style.Palette, times ...string) ([]string, canvas.Style) {
	if st.Loading {
		return []string{loadingText, loadingShort}, pal.Accent
	}

	return times, pal.Muted
}

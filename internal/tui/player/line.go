// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// One-line player layout, from the design's layout spec.
const (
	// shortControlsRow is the controls row of the windows too low for the queue, below the top
	// padding, the info line, and a blank row.
	shortControlsRow = 3
)

// DrawLine draws the one-line player below the divider. The info line comes first, then a blank
// row, the controls, and the progress row on the last row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - row: the info row.
//   - tr: where the controls go, below the info row, with the volume's edge.
//   - playing: what the player shows, with the state, the control icons, and what the time at the
//     end of the progress shows.
//   - pal: the styles to draw with.
func DrawLine(cv *canvas.Canvas, row int, tr transport.Transport, playing *Playing, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)
	st := playing.State

	drawInfoLine(cv, inset, row, width-inset-inset, st, pal)
	transport.Draw(cv, tr, st, playing.Star(), playing.Icons, pal)
	transport.DrawEndVolume(cv, tr, st, pal)
	drawProgress(cv, inset, height-1, width-inset-inset, st, playing.End, pal)
}

// DrawShort draws the player of windows too low for the queue.
//
// From six rows, it draws the info line, then the controls, then the progress row. From seven rows,
// a blank row goes between them. At five rows, the times show beside the controls instead of the
// progress row.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - playing: what the player shows, with the state, the control icons, and what the time at the
//     end shows.
//   - pal: the styles to draw with.
func DrawShort(cv *canvas.Canvas, playing *Playing, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()
	inset := layout.PlayerInset(width)
	st := playing.State

	// Row 0 is padding, and so is the last row.
	const infoRow = 1

	drawInfoLine(cv, inset, infoRow, width-inset-inset, st, pal)

	tr := transport.Transport{
		Center: width / layout.Halves, Row: shortControlsRow, Gap: transport.ModeGap, Edge: width - inset,
		Follows: transport.FollowsVolume, Boxed: false,
	}
	if height == layout.MinHeight {
		tr.Follows = transport.FollowsTimes
	}

	transport.Draw(cv, tr, st, playing.Star(), playing.Icons, pal)

	if tr.Follows == transport.FollowsTimes {
		transport.DrawTimes(cv, tr, inset, st, playing.End, pal)

		return
	}

	transport.DrawEndVolume(cv, tr, st, pal)
	drawProgress(cv, inset, height-1-1, width-inset-inset, st, playing.End, pal)
}

// drawInfoLine draws "Title · Artist" centered in a span, dropping the artist first when space runs
// out and scrolling the title where it is cut.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the left column of the span.
//   - row: the row to draw on.
//   - width: the width of the span in cells.
//   - st: the playback state to show.
//   - pal: the styles to draw with.
func drawInfoLine(cv *canvas.Canvas, col, row, width int, st *playback.State, pal *style.Palette) {
	item, ok := st.NowPlaying()
	if !ok {
		text := canvas.Fit(caption.IdleTitle, width)
		cv.Text(col+centered(width, canvas.Width(text)), row, text, pal.MutedBold, -1)

		return
	}

	title := cv.Scrolled(item.Title, width)
	artist := ""

	if rest := width - canvas.Width(title); item.Artist != "" && rest > canvas.Width(style.Separator) {
		artist = canvas.Fit(style.Separator+item.Artist, rest)
	}

	start := col + centered(width, canvas.Width(title)+canvas.Width(artist))

	// A title at rest is cut and unfolds under the pointer, where this draws it whole.
	whole := item.Title
	if title != canvas.Fit(whole, width) {
		whole = title
	}

	written := cv.FitText(start, row, whole, pal.Title, canvas.Width(title))

	if artist != "" {
		cv.FitText(start+written, row, style.Separator+item.Artist, pal.Muted, canvas.Width(artist))
	}
}

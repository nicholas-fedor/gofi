// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Bar is the scrollbar of a list, with the window of the list's rows that shows and where the bar
// runs.
type Bar struct {
	// ID names the list the bar scrolls, which its owner tells apart in [To].
	ID any
	// Track is the cells the bar runs along, one column beside the rows of the list.
	Track layout.Rect
	// First is the first row of the list that shows.
	First int
	// Visible is how many rows of the list show.
	Visible int
	// Total is how many rows the list holds, or has loaded while more may follow.
	Total int
	// Focused reports whether the list's panel has the focus, which lights the thumb.
	Focused bool
}

// Zone is the zone of a scrollbar, which a press or a drag on it reads, and whose cells are the
// bar's track.
type Zone struct {
	// ID names the list the bar scrolls.
	ID any
	// First is the first row of the list that shows.
	First int
	// Visible is how many rows of the list show.
	Visible int
	// Total is how many rows the list holds.
	Total int
}

// minThumb is the shortest thumb, in cells, which is long enough to grab.
const minThumb = 2

// Column returns the last column of an area, where the scrollbar of the list that fills the area
// runs.
//
// Parameters:
//   - area: the area the list takes.
//
// Returns:
//   - layout.Rect: one column, as tall as the area.
func Column(area *layout.Rect) layout.Rect {
	return layout.Rect{Col: area.Col + area.Width - 1, Row: area.Row, Width: 1, Height: area.Height}
}

// Draw draws a list's scrollbar and marks it as a [Zone], while the list has more rows than show.
//
// The track is the right half of each cell in surface-alt. The thumb covers the cells of the rows
// that show, at least 2, in the accent while the list's panel has the focus and dim otherwise. It
// moves a whole cell at a time.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - bar: the bar.
//   - pal: the styles of the list's panel.
func Draw(cv *canvas.Canvas, bar *Bar, pal *style.Palette) {
	track := bar.Track
	if track.Height <= 0 || bar.Total <= bar.Visible {
		return
	}

	rail := pal.Base

	rail.FG = pal.Theme.Color(theme.SurfaceAlt)

	knob := pal.Dim
	if bar.Focused {
		knob = pal.Accent
	}

	top, length := thumb(track.Height, bar.First, bar.Visible, bar.Total)

	for row := range track.Height {
		paint := rail
		if row >= top && row < top+length {
			paint = knob
		}

		cv.Text(track.Col, track.Row+row, style.GlyphScroll, paint, 1)
	}

	cv.Mark(track.Col, track.Row, 1, track.Height, Zone{
		ID: bar.ID, First: bar.First, Visible: bar.Visible, Total: bar.Total,
	})
}

// thumb returns where a thumb starts on its track and how many cells it covers.
//
// Parameters:
//   - height: the track's cells.
//   - first: the first row that shows.
//   - visible: how many rows show.
//   - total: how many rows the list holds, which is more than visible for a list with a bar.
//
// Returns:
//   - top: the thumb's first cell, counted from the track's top.
//   - length: the thumb's cells.
//
//nolint:nonamedreturns // Same-type returns need names.
func thumb(height, first, visible, total int) (top, length int) {
	length = min(max((height*visible+total/2)/total, minThumb), height)

	spare, scroll := height-length, total-visible
	if spare <= 0 || scroll <= 0 {
		return 0, length
	}

	first = min(max(first, 0), scroll)

	return (first*spare + scroll/2) / scroll, length
}

// firstAt returns the first row that shows while the thumb starts at a point of its track.
//
// Parameters:
//   - zone: the bar.
//   - height: the track's cells.
//   - top: the thumb's top, in parts of a row from the track's top, which may fall off the track.
//   - parts: how many parts a row holds.
//
// Returns:
//   - int: the first row, from 0 to the last that still fills the rows that show.
func firstAt(zone *Zone, height, top, parts int) int {
	_, length := thumb(height, zone.First, zone.Visible, zone.Total)

	spare, scroll := (height-length)*parts, zone.Total-zone.Visible
	if spare <= 0 || scroll <= 0 {
		return 0
	}

	top = min(max(top, 0), spare)

	return (top*scroll + spare/2) / spare
}

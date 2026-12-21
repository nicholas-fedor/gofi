// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// BoxZone is the search box in the header, which opens the Search view.
type BoxZone struct{}

// HelpZone is the help hint in the header, which opens the help overlay.
type HelpZone struct{}

// Values is what the header shows.
type Values struct {
	// Crumbs is the breadcrumb after gofi's name, the last part of which is the current place.
	Crumbs []string
	// Note is the text left of the help hint, such as the sleep timer's time left, or nil for none.
	// It lists the forms of that text from the widest, and the first that fits is drawn.
	Note []string
	// Box is the search box.
	Box Box
}

// CrumbZone is a part of the breadcrumb before the current place, which a click goes back to.
type CrumbZone struct {
	// Up is how many places back from the current one the part names.
	Up int
}

// Header layout, from the compact and full design boards.
const (
	// searchInset is how far the compact layout's search box starts from each side of the header.
	searchInset = 20
	// fullBoxWidth is the width of the search box, which the full layout centers on the window.
	fullBoxWidth = 44
	// helpOffset is how far left of the right edge the help hint starts.
	helpOffset = 8
	// helpTextGap is the space from the question mark to the help label.
	helpTextGap = 2
	// crumbSeparator separates the parts of the header breadcrumb.
	crumbSeparator = " › "
	// crumbGap is the space between the breadcrumb and a search box it pushes right.
	crumbGap = 2
	// helpCopy follows the help key in the header.
	helpCopy = "help"
	// noteGap is the space between the note and the help hint.
	noteGap = 3
)

// Draw draws the top row with gofi's name and the breadcrumb, the search box, the note, and the
// help hint.
//
// The box goes 20 cells in from each side of the window in the compact layout, and 44 cells wide in
// the middle of the full one. It starts further right, 2 cells after the breadcrumb, when the
// breadcrumb would otherwise end nearer to it.
//
// The breadcrumb is cut short where it would leave the box narrower than its least width.
//
// The note ends 3 cells before the help hint, in its first text that leaves a blank cell after the
// box, or not at all.
//
// A click on the box opens the search, and one on the hint opens the help overlay.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - vals: what the header shows.
//   - mode: the layout, the compact, or the full one.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, vals *Values, mode layout.Mode, pal *style.Palette) {
	width := cv.Width()
	place := boxPlace(width, mode)
	boxEnd := place.Col + place.Width

	cv.Fill(0, 0, width, 1, pal.Style(theme.Text, theme.Surface, false))

	crumbsEnd := drawCrumbs(cv, vals.Crumbs, boxEnd-vals.Box.least()-crumbGap, pal)
	boxCol := max(place.Col, crumbsEnd+crumbGap)

	cv.Mark(boxCol, 0, boxEnd-boxCol, 1, BoxZone{})
	vals.Box.drawOn(cv, boxCol, boxEnd, pal)

	noteEnd := width - helpOffset - noteGap

	for _, note := range vals.Note {
		if start := noteEnd - canvas.Width(note); start > boxEnd {
			cv.Text(start, 0, note, pal.Style(theme.TextMuted, theme.Surface, false), -1)

			break
		}
	}

	cv.Text(width-helpOffset, 0, "?", pal.Style(theme.TextMuted, theme.Surface, true), 1)
	cv.Text(width-helpOffset+helpTextGap, 0, helpCopy, pal.Style(theme.TextDim, theme.Surface, false), -1)
	cv.MarkHover(width-helpOffset, 0, helpTextGap+canvas.Width(helpCopy), 1, HelpZone{})
}

// boxPlace returns where the search box goes on the top row. It is 44 cells wide in the middle of
// the full layout, and 20 cells in from each side of the window in the compact one.
//
// Parameters:
//   - width: the window width.
//   - mode: the layout.
//
// Returns:
//   - layout.Rect: the box's place on the top row.
func boxPlace(width int, mode layout.Mode) layout.Rect {
	if mode == layout.Full {
		return layout.Rect{Col: (width - fullBoxWidth) / layout.Halves, Row: 0, Width: fullBoxWidth, Height: 1}
	}

	return layout.Rect{Col: searchInset, Row: 0, Width: width - searchInset - searchInset, Height: 1}
}

// drawCrumbs draws the app name and the breadcrumb after it, with the last part in bold. Each part
// before the last takes the clicks that go back to it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - crumbs: the parts of the breadcrumb.
//   - end: the column the breadcrumb must not reach. Parts are cut short to end before it.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the first column right of the breadcrumb.
func drawCrumbs(cv *canvas.Canvas, crumbs []string, end int, pal *style.Palette) int {
	col := layout.Margin + cv.Text(layout.Margin, 0, build.Name, pal.Style(theme.Accent, theme.Surface, true), -1)

	for i, crumb := range crumbs {
		col += cv.Text(col, 0, crumbSeparator, pal.Style(theme.TextDim, theme.Surface, false), -1)

		last := i == len(crumbs)-1
		written := cv.Text(col, 0, canvas.Fit(crumb, end-col), pal.Style(theme.Text, theme.Surface, last), -1)

		if !last && written > 0 {
			cv.MarkHover(col, 0, written, 1, CrumbZone{Up: len(crumbs) - 1 - i})
		}

		col += written
	}

	return col
}

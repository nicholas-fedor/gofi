// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// tab is one of the library sections in the tab strip.
type tab int

// Tabs, in the order of the tab strip and the sidebar. Their number is the key that opens them.
const (
	// tabArtists browses artists.
	tabArtists tab = iota + 1
	// tabAlbums lists albums.
	tabAlbums
	// tabTracks lists tracks.
	tabTracks
	// tabPlaylists lists the playlists of one source.
	tabPlaylists
	// tabQueue shows the play queue.
	tabQueue
	// tabRadio lists radio stations.
	tabRadio
	// tabSources lists music sources.
	tabSources
)

// Header layout, from the compact and full design boards.
const (
	// searchInset is how far the search box starts from each side of the header.
	searchInset = 20
	// helpOffset is how far left of the right edge the help hint starts.
	helpOffset = 8
	// tabsCol is the first column of the tab strip.
	tabsCol = 2
	// helpTextGap is the space from the question mark to the help label.
	helpTextGap = 2
	// tabGap is the space between tabs, none, so the seven tabs fit in 80 columns.
	tabGap = 0
	// crumbSeparator separates the parts of the header breadcrumb.
	crumbSeparator = " › "
	// crumbGap is the space between the breadcrumb and a search box it pushes right.
	crumbGap = 2
	// helpCopy follows the help key in the header.
	helpCopy = "help"
	// queueTitle names the Queue view.
	queueTitle = "Queue"
	// sourcesTitle names the Sources view.
	sourcesTitle = "Sources"
)

// key returns the key that opens the tab.
//
// Returns:
//   - string: the tab's number.
func (t tab) key() string {
	return strconv.Itoa(int(t))
}

// tabs returns every tab in strip order, which is the order of their numbers.
//
// Returns:
//   - []tab: the tabs.
func tabs() []tab {
	every := make([]tab, 0, int(tabSources))

	for each := tabArtists; each <= tabSources; each++ {
		every = append(every, each)
	}

	return every
}

// drawHeader draws the top row: the breadcrumb, the search box and the help hint. The box takes its
// place on the row, or starts further right when the breadcrumb reaches it. The breadcrumb is cut
// short where it would leave the box too narrow for its short placeholder,
// [searchview.ShortPlaceholder]. A click on the box opens the search, and one on the hint opens the
// help overlay.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - crumbs: the breadcrumb after the app name, the last one being the current place.
//   - box: what the search box shows.
//   - place: where the search box goes on the top row.
//   - pal: the styles to draw with.
func drawHeader(cv *canvas.Canvas, crumbs []string, box *searchview.Box, place *layout.Rect, pal *style.Palette) {
	width := cv.Width()
	boxEnd := place.Col + place.Width

	cv.Fill(0, 0, width, 1, pal.Style(theme.Text, theme.Surface, false))

	narrowest := searchview.Padding + canvas.Width(searchview.ShortPlaceholder)
	crumbsEnd := drawCrumbs(cv, crumbs, boxEnd-narrowest-crumbGap, pal)
	boxCol := max(place.Col, crumbsEnd+crumbGap)

	cv.Mark(boxCol, 0, boxEnd-boxCol, 1, searchBoxZone{})
	searchview.DrawBox(cv, boxCol, boxEnd, box, pal)

	cv.Text(width-helpOffset, 0, "?", pal.Style(theme.TextMuted, theme.Surface, true), 1)
	cv.Text(width-helpOffset+helpTextGap, 0, helpCopy, pal.Style(theme.TextDim, theme.Surface, false), -1)
	cv.Mark(width-helpOffset, 0, helpTextGap+canvas.Width(helpCopy), 1, helpZone{})
}

// compactBoxPlace returns where the compact layout's search box goes: 20 cells in from each side of
// the window.
//
// Parameters:
//   - width: the window width.
//
// Returns:
//   - layout.Rect: the box's place on the top row.
func compactBoxPlace(width int) layout.Rect {
	return layout.Rect{Col: searchInset, Row: 0, Width: width - searchInset - searchInset, Height: 1}
}

// drawCrumbs draws the app name and the breadcrumb after it, with the last part in bold.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - crumbs: the parts of the breadcrumb.
//   - end: the column the breadcrumb must not reach. Parts are cut short to end before it.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the column just right of the breadcrumb.
func drawCrumbs(cv *canvas.Canvas, crumbs []string, end int, pal *style.Palette) int {
	col := layout.Margin + cv.Text(layout.Margin, 0, appName, pal.Style(theme.Accent, theme.Surface, true), -1)

	for i, crumb := range crumbs {
		col += cv.Text(col, 0, crumbSeparator, pal.Style(theme.TextDim, theme.Surface, false), -1)
		col += cv.Text(col, 0, canvas.Fit(crumb, end-col), pal.Style(theme.Text, theme.Surface, i == len(crumbs)-1), -1)
	}

	return col
}

// drawTabs draws the tab strip on row, highlighting active. A click on a tab opens its view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the row to draw on.
//   - specs: the tabs, in strip order.
//   - active: the open tab.
//   - pal: the styles to draw with.
func drawTabs(cv *canvas.Canvas, row int, specs []tabSpec, active tab, pal *style.Palette) {
	cv.Fill(0, row, cv.Width(), 1, pal.Style(theme.Text, theme.Surface, false))

	col := tabsCol

	for i := range specs {
		each := specs[i].kind
		numberStyle := pal.Style(theme.TextDim, theme.Surface, false)
		nameStyle := pal.Style(theme.Text, theme.Surface, false)

		if each == active {
			numberStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, false)
			nameStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, true)
		}

		// Each tab is " N Name ", with no cells between tabs.
		start := col

		col += cv.Text(col, row, " "+each.key()+" ", numberStyle, -1)
		col += cv.Text(col, row, specs[i].title+" ", nameStyle, -1)

		cv.Mark(start, row, col-start, 1, tabZone{tab: each})

		col += tabGap
	}
}

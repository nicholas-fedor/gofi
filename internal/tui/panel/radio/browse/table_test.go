// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// drawnBrowseRows draws Browse's visible stations alone on a canvas the width of the board's
// panel, with the zero item playing unless playing names one.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - playing: the current station's item.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its plain rows.
func drawnBrowseRows(t *testing.T, bs *Browser, playing *queue.Item) (*canvas.Canvas, []string) {
	t.Helper()

	return drawnRowsFrom(t, bs, playing, 0, rigRows())
}

// drawnRowsFrom draws some of Browse's station rows, from a first one, on a canvas as wide as the
// Radio panel.
//
// Parameters:
//   - t: the test.
//   - bs: Browse's state.
//   - playing: the current item, or the zero item.
//   - first: the first station drawn.
//   - height: how many rows are drawn.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its rows as plain text.
func drawnRowsFrom(
	t *testing.T, bs *Browser, playing *queue.Item, first, height int,
) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	width := radio.Panel().Width
	cv := canvas.New(width, height, pal.Base)
	rows := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: height}

	drawRows(cv, &rows, bs, first, &marks{playing: playing, streams: nil, failed: nil}, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestBrowseRowNotes covers the rows without a station:
//   - the first stations loading.
//   - a query that found none.
//   - a directory that did not answer.
//   - a station still loading below the loaded ones, as bars.
//   - a later page that failed.
func TestBrowseRowNotes(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	none := queue.Item{}

	asking(t, r.bs)
	_, rows := drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphLoading+loadingCopy)

	deliver(r.bs, 0, catalog.Page[directory.Station]{Items: nil, Total: catalog.TotalUnknown})
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], noStationsCopy)

	asking(t, r.bs)
	fail(r.bs, 0)
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphFailed+" "+filters.OfflineCopy+style.Separator+keymap.Refresh)

	asking(t, r.bs)
	deliver(r.bs, 0, catalog.Page[directory.Station]{Items: stationsUpTo(catalog.DefaultPageSize), Total: 250})
	cv, rows := drawnRowsFrom(t, r.bs, &none, catalog.DefaultPageSize-1, 3)
	assert.Empty(t, strings.TrimSpace(rows[1]), "a station still loading shows as bars")
	alt := designtest.Palette(t).Theme.Color(theme.SurfaceAlt)
	assert.True(t, hasBG(cv, 1, alt), "its bars")

	r.bs.results.Point(catalog.DefaultPageSize)
	_ = r.bs.results.Load(t.Context(), r.bs.gen)
	fail(r.bs, 1)
	_, rows = drawnRowsFrom(t, r.bs, &none, catalog.DefaultPageSize-1, 3)
	assert.Contains(t, rows[1], filters.OfflineCopy, "a later page that failed")
}

// TestBrowseRowLooks covers the styles of the station rows:
//   - the station under the cursor in the selection colors.
//   - the playing station's marker and name in the playing color.
//   - the country in text-dim.
func TestBrowseRowLooks(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	found := radio.BrowseStations()

	asking(t, r.bs)
	deliver(r.bs, 0, catalog.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.results.Point(1)

	playing := queue.Item{Ref: found[0].StreamURL()}
	cv, rows := drawnBrowseRows(t, r.bs, &playing)

	cols := layoutColumns(&layout.Rect{Col: 1, Row: 0, Width: radio.Panel().Width - style.BorderCells, Height: 1})

	require.True(t, strings.HasPrefix(rows[0], " "+style.GlyphPlaying+" "+found[0].Name[:10]), rows[0])
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), cv.StyleAt(cols.station.Col, 0))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(cols.station.Col, 1))

	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(cols.country.Col, 2))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), cv.StyleAt(cols.codec.Col, 2))
	assert.Len(t, rows, rigRows())
}

// TestBrowseRowFailed covers stations that would not play. They show the failed mark in the
// error color, with the row in text-dim. The playing station keeps its marker and colors,
// though it failed before it played.
func TestBrowseRowFailed(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	found := radio.BrowseStations()

	asking(t, r.bs)
	deliver(r.bs, 0, catalog.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.results.Point(2)

	playing := queue.Item{Ref: found[0].StreamURL()}
	failed := map[string]bool{found[0].StreamURL(): true, found[1].StreamURL(): true}

	width := radio.Panel().Width
	area := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: rigRows()}
	cv := canvas.New(width, rigRows(), pal.Base)
	drawRows(cv, &area, r.bs, 0, &marks{playing: &playing, streams: nil, failed: failed}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	cols := layoutColumns(&area)

	require.True(t, strings.HasPrefix(rows[0], " "+style.GlyphPlaying+" "), rows[0])
	require.True(t, strings.HasPrefix(rows[1], " "+style.GlyphFailed+" "+found[1].Name[:10]), rows[1])

	dim := pal.Style(theme.TextDim, theme.Background, false)
	assert.Equal(t, pal.Style(theme.Error, theme.Background, false), cv.StyleAt(area.Col, 1))
	assert.Equal(t, dim, cv.StyleAt(cols.station.Col, 1))
	assert.Equal(t, dim, cv.StyleAt(cols.codec.Col, 1))
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), cv.StyleAt(cols.station.Col, 0))
}

// asking starts an empty listing of Browse's stations under a new query number. Its first page
// is requested and not yet delivered, as a new query's is.
//
// Parameters:
//   - t: the test.
//   - bs: Browse's state.
func asking(t *testing.T, bs *Browser) {
	t.Helper()

	bs.gen++
	bs.results.Reset("", bs.gen, func(context.Context, int, int) (catalog.Page[directory.Station], error) {
		return catalog.Page[directory.Station]{}, nil
	}, catalog.Paging{})

	_ = bs.results.Load(t.Context(), bs.gen)
}

// deliver gives Browse's listing one page of stations, as the page of its query.
//
// Parameters:
//   - bs: Browse's state.
//   - index: the page's place in the listing.
//   - page: the page.
func deliver(bs *Browser, index int, page catalog.Page[directory.Station]) {
	bs.results.Land(&list.PageMsg[directory.Station]{
		Err: nil, Key: "", Page: page, Index: index, Gen: bs.gen, Run: bs.results.Run(),
	}, bs.gen)
}

// fail fails one page of Browse's listing, as the page of its query.
//
// Parameters:
//   - bs: Browse's state.
//   - index: the page's place in the listing.
func fail(bs *Browser, index int) {
	bs.results.Land(&list.PageMsg[directory.Station]{
		Err: errDirectory, Key: "", Page: catalog.Page[directory.Station]{}, Index: index, Gen: bs.gen,
		Run: bs.results.Run(),
	}, bs.gen)
}

// stationsUpTo returns n stations, each named by its place.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - []directory.Station: the stations.
func stationsUpTo(n int) []directory.Station {
	out := make([]directory.Station, 0, n)
	for i := range n {
		out = append(out, directory.Station{Name: "Station " + strconv.Itoa(i)})
	}

	return out
}

// rigRows returns how many stations the test rig's Browse shows, below its search field and its
// filters, inside the Radio panel's border.
//
// Returns:
//   - int: the rows.
func rigRows() int {
	return radio.Panel().Height - style.BorderCells - head
}

// TestBrowseLayout covers the columns of the 120x36 Browse board, and a panel too narrow for the
// station and the tags leaving them no room.
func TestBrowseLayout(t *testing.T) {
	t.Parallel()

	panel := radio.Panel()
	inside := layout.Rect{Col: panel.Col + 1, Row: 0, Width: panel.Width - style.BorderCells, Height: 1}
	cols := layoutColumns(&inside)

	// tests lists each column's first cell and width on the board.
	tests := []struct {
		got  table.Column
		col  int
		size int
	}{
		{cols.station, 27, 34},
		{cols.codec, 62, 5},
		{cols.kbps, 69, 4},
		{cols.country, 75, 4},
		{cols.tags, 81, 26},
		{cols.votes, 109, 9},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.col, tt.got.Col, tt.got.Title)
		assert.Equal(t, tt.size, tt.got.Width, tt.got.Title)
	}

	assert.Len(t, cols.all(), len(tests))

	narrow := layoutColumns(&layout.Rect{Col: 0, Row: 0, Width: 30, Height: 1})
	assert.Zero(t, narrow.station.Width)
	assert.Zero(t, narrow.tags.Width)
}

// TestBrowseCellTexts covers the codec, bitrate and tags as the list shows them:
//   - HLS for a stream over HLS.
//   - nothing for a codec or a bitrate the directory does not know.
//   - the tags cut short, without the comma a cut ends on.
func TestBrowseCellTexts(t *testing.T) {
	t.Parallel()

	assert.Equal(t, hlsCopy, codecText(&directory.Station{Codec: "UNKNOWN", HLS: true}))
	assert.Empty(t, codecText(&directory.Station{Codec: "unknown"}))
	assert.Equal(t, "AAC+", codecText(&directory.Station{Codec: "AAC+"}))

	assert.Empty(t, kbpsText(&directory.Station{Bitrate: 0}))
	assert.Equal(t, "1441", kbpsText(&directory.Station{Bitrate: 1441}))

	// tests lists tags, a width and what the list shows.
	tests := []struct {
		want  string
		tags  []string
		width int
	}{
		{"ballads, eclectic, greek", []string{"ballads", "eclectic", "greek"}, 26},
		{"california, alternative…", []string{"california", "alternative", "eclectic", "rock"}, 26},
		{"california, eclectic, fre…", []string{"california", "eclectic", "free", "internet"}, 26},
		{"", []string{"jazz"}, 0},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, tagsText(tt.tags, tt.width))
	}

	assert.Equal(t, "Radio Paradise Main Mix (EU) 64k…", fitCut("Radio Paradise Main Mix (EU) 64k AAC", 34, " "))
	assert.Equal(t, "NTS Radio 1", fitCut("NTS Radio 1", 34, " "))
}

// hasBG reports whether a row of a canvas has a cell on a background color.
//
// Parameters:
//   - cv: the canvas.
//   - row: the row.
//   - bg: the background color.
//
// Returns:
//   - bool: whether a cell of the row is on it.
func hasBG(cv *canvas.Canvas, row int, bg color.Color) bool {
	for col := range cv.Width() {
		if cv.StyleAt(col, row).BG == bg {
			return true
		}
	}

	return false
}

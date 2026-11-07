// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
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
func drawnBrowseRows(t *testing.T, bs *Browser, playing *playback.Item) (*canvas.Canvas, []string) {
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
	t *testing.T, bs *Browser, playing *playback.Item, first, height int,
) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	width := designtest.RadioPanel().Width
	cv := canvas.New(width, height, pal.Base)
	rows := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: height}

	drawRows(cv, &rows, bs, first, &marks{playing: playing, streams: nil, failed: nil}, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestBrowseRowNotes covers the rows that hold no station:
//   - the first stations on their way.
//   - a query that found none.
//   - a directory that did not answer.
//   - a station still loading below the loaded ones.
//   - a later page that failed.
func TestBrowseRowNotes(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	none := playback.Item{}

	asking(t, r.bs)
	_, rows := drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphLoading+loadingCopy)

	deliver(r.bs, 0, media.Page[directory.Station]{Items: nil, Total: media.TotalUnknown})
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], browseNoStationsCopy)

	asking(t, r.bs)
	fail(r.bs, 0)
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphFailed+" "+offlineCopy+style.Separator+keymap.Refresh)

	asking(t, r.bs)
	deliver(r.bs, 0, media.Page[directory.Station]{Items: stationsUpTo(paging.DefaultPageSize), Total: 250})
	_, rows = drawnRowsFrom(t, r.bs, &none, paging.DefaultPageSize-1, 3)
	assert.Equal(t, style.GlyphPending, strings.TrimSpace(rows[1]), "a station still loading")

	r.bs.results.Point(paging.DefaultPageSize)
	_ = r.bs.results.Load(t.Context(), r.bs.gen)
	fail(r.bs, 1)
	_, rows = drawnRowsFrom(t, r.bs, &none, paging.DefaultPageSize-1, 3)
	assert.Contains(t, rows[1], offlineCopy, "a later page that failed")
}

// TestBrowseRowLooks covers the styles of the station rows:
//   - the station under the cursor in the selection colors.
//   - the playing station's marker and name in the playing color.
//   - the country in text-dim.
func TestBrowseRowLooks(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	found := designtest.BrowseStations()

	asking(t, r.bs)
	deliver(r.bs, 0, media.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.results.Point(1)

	playing := playback.Item{Ref: found[0].StreamURL()}
	cv, rows := drawnBrowseRows(t, r.bs, &playing)

	cols := browseLayoutColumns(&layout.Rect{Col: 1, Row: 0, Width: designtest.RadioPanel().Width - style.BorderCells, Height: 1})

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
	found := designtest.BrowseStations()

	asking(t, r.bs)
	deliver(r.bs, 0, media.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.results.Point(2)

	playing := playback.Item{Ref: found[0].StreamURL()}
	failed := map[string]bool{found[0].StreamURL(): true, found[1].StreamURL(): true}

	width := designtest.RadioPanel().Width
	area := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: rigRows()}
	cv := canvas.New(width, rigRows(), pal.Base)
	drawRows(cv, &area, r.bs, 0, &marks{playing: &playing, streams: nil, failed: failed}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	cols := browseLayoutColumns(&area)

	require.True(t, strings.HasPrefix(rows[0], " "+style.GlyphPlaying+" "), rows[0])
	require.True(t, strings.HasPrefix(rows[1], " "+style.GlyphFailed+" "+found[1].Name[:10]), rows[1])

	dim := pal.Style(theme.TextDim, theme.Background, false)
	assert.Equal(t, pal.Style(theme.Error, theme.Background, false), cv.StyleAt(area.Col, 1))
	assert.Equal(t, dim, cv.StyleAt(cols.station.Col, 1))
	assert.Equal(t, dim, cv.StyleAt(cols.codec.Col, 1))
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), cv.StyleAt(cols.station.Col, 0))
}

// asking starts an empty listing of Browse's stations under a new query number. Its first page
// is asked for, as a query's is before its first page lands.
//
// Parameters:
//   - t: the test.
//   - bs: Browse's state.
func asking(t *testing.T, bs *Browser) {
	t.Helper()

	bs.gen++
	bs.results.Reset("", bs.gen, func(context.Context, int, int) (media.Page[directory.Station], error) {
		return media.Page[directory.Station]{}, nil
	})

	_ = bs.results.Load(t.Context(), bs.gen)
}

// deliver lands one page of stations in Browse's listing, as the page of its query.
//
// Parameters:
//   - bs: Browse's state.
//   - index: the page's place in the listing.
//   - page: the page.
func deliver(bs *Browser, index int, page media.Page[directory.Station]) {
	bs.results.Land(&list.PageMsg[directory.Station]{Err: nil, Key: "", Page: page, Index: index, Gen: bs.gen}, bs.gen)
}

// fail fails one page of Browse's listing, as the page of its query.
//
// Parameters:
//   - bs: Browse's state.
//   - index: the page's place in the listing.
func fail(bs *Browser, index int) {
	bs.results.Land(&list.PageMsg[directory.Station]{
		Err: errDirectory, Key: "", Page: media.Page[directory.Station]{}, Index: index, Gen: bs.gen,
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
	return designtest.RadioPanel().Height - style.BorderCells - head
}

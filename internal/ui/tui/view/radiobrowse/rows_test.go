// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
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
func drawnBrowseRows(t *testing.T, bs *State, playing *playback.Item) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	width := designtest.RadioPanel().Width
	cv := canvas.New(width, bs.rows, pal.Base)
	rows := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: bs.rows}

	drawRows(cv, &rows, bs, 0, &marks{playing: playing, streams: nil, failed: nil}, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestBrowseRowNotes covers the rows that hold no station: the first stations on their way, a
// query that found none, a directory that did not answer, a station still loading below the
// loaded ones, and a later page that failed.
func TestBrowseRowNotes(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	none := playback.Item{}

	r.bs.results.Missing(0, r.bs.rows)
	_, rows := drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphLoading+loadingCopy)

	deliver(r.bs.results, 0, media.Page[directory.Station]{Items: nil, Total: media.TotalUnknown})
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], noStationsCopy)

	r.bs.results.Reset()
	r.bs.results.Missing(0, r.bs.rows)
	r.bs.results.Fail(0, errDirectory)
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[0], style.GlyphFailed+" "+offlineCopy+style.Separator+keymap.Refresh)

	r.bs.rows = 3
	r.bs.results = paging.NewWindow[directory.Station](2)
	deliver(r.bs.results, 0, media.Page[directory.Station]{Items: designtest.BrowseStations()[:2], Total: 9})
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Equal(t, style.GlyphPending, strings.TrimSpace(rows[2]), "a station still loading")

	r.bs.results.Missing(2, r.bs.rows)
	r.bs.results.Fail(1, errDirectory)
	_, rows = drawnBrowseRows(t, r.bs, &none)
	assert.Contains(t, rows[2], offlineCopy, "a later page that failed")
}

// TestBrowseRowLooks covers the station under the cursor in the selection colors, the playing
// station's marker and name in the playing color, and the country in text-dim.
func TestBrowseRowLooks(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	found := designtest.BrowseStations()

	deliver(r.bs.results, 0, media.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.pos.Cursor = 1

	playing := playback.Item{Ref: found[0].StreamURL()}
	cv, rows := drawnBrowseRows(t, r.bs, &playing)

	cols := layoutColumns(&layout.Rect{Col: 1, Row: 0, Width: designtest.RadioPanel().Width - style.BorderCells, Height: 1})

	require.True(t, strings.HasPrefix(rows[0], " "+style.GlyphPlaying+" "+found[0].Name[:10]), rows[0])
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), cv.StyleAt(cols.station.Col, 0))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(cols.station.Col, 1))

	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), cv.StyleAt(cols.country.Col, 2))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), cv.StyleAt(cols.codec.Col, 2))
	assert.Len(t, rows, r.bs.rows)
}

// TestBrowseRowFailed covers stations that would not play: the failed mark in the error color with
// the row in text-dim, while the playing station keeps its marker and colors though it failed
// before it played.
func TestBrowseRowFailed(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	found := designtest.BrowseStations()

	deliver(r.bs.results, 0, media.Page[directory.Station]{Items: found[:3], Total: 3})
	r.bs.pos.Cursor = 2

	playing := playback.Item{Ref: found[0].StreamURL()}
	failed := map[string]bool{found[0].StreamURL(): true, found[1].StreamURL(): true}

	width := designtest.RadioPanel().Width
	area := layout.Rect{Col: 1, Row: 0, Width: width - style.BorderCells, Height: r.bs.rows}
	cv := canvas.New(width, r.bs.rows, pal.Base)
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

// deliver lands a page in win as a fetch that Missing asked for would.
//
// Parameters:
//   - win: the window.
//   - index: the index of the page.
//   - page: the page the directory returned.
func deliver(win *paging.Window[directory.Station], index int, page media.Page[directory.Station]) {
	win.Request(index)
	win.Store(index, page)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// boardLook returns what the Playlists boards draw the panel with: no favorites, no covers, and
// the pickers of a source in recently added order, with their labels, as the 120x36 boards show
// them.
func boardLook(pal *style.Palette, source string) *look {
	picker, label := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.TextDim, theme.Background, false)

	return &look{
		favorites:   favoriteRefs{},
		cover:       func(*catalog.Album) *artwork.Tile { return nil },
		detailCover: nil,
		menus: []style.Segment{
			{Style: label, Text: "source "},
			{Style: picker, Text: source + style.MenuArrow},
			{Style: picker, Text: style.Separator},
			{Style: label, Text: "sort "},
			{Style: picker, Text: "Recently added" + style.MenuArrow},
		},
	}
}

// drawPanel draws the view in a canvas the size of the full layout's main panel, with the panel
// at its top left. It draws in the playback state of the YouTube boards.
func drawPanel(t *testing.T, s *State, drawn *look) (*canvas.Canvas, style.Panel, bool) {
	t.Helper()

	pal := designtest.Palette(t)
	st := playlists.YouTubePlayback()
	cv := canvas.New(fullWidth, fullHeight, pal.Base)

	spec, listed := s.panel(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &st, drawn, pal)

	return cv, spec, listed
}

// zoneTags returns the tags of the zones a canvas holds.
func zoneTags(cv *canvas.Canvas) map[any]bool {
	found := map[any]bool{}
	for _, zone := range cv.Zones() {
		found[zone.Tag] = true
	}

	return found
}

// rowText returns the text of a table row: its first cell, then its note.
func rowText(row *table.Row) string {
	var text strings.Builder

	if len(row.Cells) > 0 {
		text.WriteString(row.Cells[0])
	}

	for _, seg := range row.Note {
		text.WriteString(seg.Text)
	}

	return text.String()
}

// TestDrawMatchesBoard covers the list drawing the Playlists panel of the 120x36 YouTube board
// cell for cell: its title and count, the toolbar where the Albums title keeps it, the pickers,
// the columns, the playing marker on Liked Music and the range of the rows in view.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	panel := layout.Rect{Col: 24, Row: 1, Width: fullWidth, Height: fullHeight}
	cv, spec, listed := drawPanel(t, r.s, boardLook(pal, "YouTube"))

	assert.True(t, listed)
	assert.Equal(t, Title, spec.Title)
	assert.Equal(t, "14", spec.Count)
	assert.Equal(t, strings.Join(designtest.Region(t, "playlists-120x36.txt", &panel), "\n"), cv.Plain())

	albumsTop := designtest.Region(t, "albums-120x36-playing.txt", &panel)[0]
	top, _, _ := strings.Cut(cv.Plain(), "\n")

	// cellOf returns the cell of the toolbar in a top border.
	cellOf := func(row string) int { return len([]rune(row[:strings.Index(row, "≡")])) }
	assert.Equal(t, cellOf(albumsTop), cellOf(top), "the toolbar keeps its place")
}

// TestDrawZones covers the zones of the panel: a row per playlist in view and the List and Grid
// buttons, a card per playlist in view in the grid, and the detail, which draws in place of the
// listing.
func TestDrawZones(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	look := boardLook(pal, "YouTube")

	cv, _, _ := drawPanel(t, r.s, look)
	list := zoneTags(cv)
	assert.True(t, list[RowZone{Index: 0}])
	assert.True(t, list[ToggleZone{Grid: false}])
	assert.True(t, list[ToggleZone{Grid: true}])

	r.s.grid.Toggle(r.s.playlists)

	grid, spec, listed := drawPanel(t, r.s, look)
	assert.True(t, listed)
	assert.True(t, zoneTags(grid)[CardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")
	assert.Contains(t, grid.Plain(), "1,287 videos")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), spec.Toolbar[1].Style, "the Grid button is active")

	r.openAt(t, 0)

	open, spec, listed := drawPanel(t, r.s, look)
	assert.False(t, listed, "the open shows in place of the listing")
	assert.Empty(t, spec.Title)
	assert.Contains(t, open.Plain(), detail.BackHint)
}

// TestEnds covers the rows of the listing that hold no playlist: the loading row, which names the
// source, the row of a listing that holds none, and the row that creates a playlist after the
// last of gofi's own.
func TestEnds(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil)
	r.s.source = "YouTube"
	build := func(playlist *catalog.Album) table.Row { return cardRow(playlist, &queue.Item{}) }

	listing := ends(r.s)
	assert.Nil(t, listing.Last)
	assert.Equal(t, loadingCopy+"YouTube", listing.Loading)
	assert.Equal(t, noPlaylistsCopy, listing.Empty)

	rows := grid.Rows(r.s.playlists, 0, 5, build, listing, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, "◐ loading playlists from YouTube…", rowText(&rows[0]))

	_, gen := r.s.generation()
	r.s.playlists.Reset(r.s.SourceKey(), gen, func(context.Context, int, int) (catalog.Page[catalog.Album], error) {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
	})
	settle(t, r.s, r.s.playlists.Load(t.Context(), gen))

	rows = grid.Rows(r.s.playlists, 0, 5, build, listing, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, noPlaylistsCopy, rowText(&rows[0]))

	r.s.creates = true
	require.NotNil(t, ends(r.s).Last)
	assert.Equal(t, newPlaylistRow(), *ends(r.s).Last)
}

// TestHead covers the top border of the Playlists panel: its title, the room its count keeps,
// the pickers and the button that shows.
func TestHead(t *testing.T) {
	t.Parallel()

	look := boardLook(designtest.Palette(t), "YouTube")

	assert.Equal(t, &grid.Head{Title: Title, Menus: look.menus, CountCells: countCells, Grid: true},
		head(look, true))
}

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
	widget "github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// boardLook returns what the Playlists boards draw the listing with. It has the pickers of a source
// in its own order, with their labels, and no covers.
//
// Parameters:
//   - pal: the palette.
//   - source: the name of the source in the picker.
//
// Returns:
//   - *look: the look.
func boardLook(pal *style.Palette, source string) *look {
	picker, label := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.TextDim, theme.Background, false)

	return &look{
		cover: func(*catalog.Playlist) *artwork.Tile { return nil },
		menus: []style.Segment{
			{Style: label, Text: "source "},
			{Style: picker, Text: source + style.MenuArrow},
			{Style: picker, Text: style.Separator},
			{Style: label, Text: "sort "},
			{Style: picker, Text: "Source order" + style.MenuArrow},
		},
	}
}

// drawPanel draws the view in a canvas the size of the full layout's main panel, with the panel at
// its top left.
//
// It draws in the playback state of the YouTube boards, with an empty set of favorites and
// placeholders for the covers.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - drawn: what to draw the listing with.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - style.Panel: the panel's frame.
//   - bool: whether the view drew its listing.
func drawPanel(t *testing.T, s *State, drawn *look) (*canvas.Canvas, style.Panel, bool) {
	t.Helper()

	pal := designtest.Palette(t)
	frame := view.Frame{Playback: new(playlists.YouTubePlayback()), Marks: favoriteRefs{}, Control: nil, Covers: noCovers{}}
	cv := canvas.New(fullWidth, fullHeight, pal.Base)

	spec, listed := s.panel(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &frame, drawn, pal)

	return cv, spec, listed
}

// zoneTags returns the tags of the zones marked on a canvas.
//
// Parameters:
//   - cv: the canvas.
//
// Returns:
//   - map[any]bool: the set of tags.
func zoneTags(cv *canvas.Canvas) map[any]bool {
	found := map[any]bool{}
	for _, zone := range cv.Zones() {
		found[zone.Tag] = true
	}

	return found
}

// rowText returns the first cell of a table row and then its note.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - string: the text.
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

// TestDrawMatchesBoard covers the list drawing the Playlists panel of the 120x36 YouTube board cell
// for cell:
//   - its title and count.
//   - the toolbar where the Albums title keeps it, and the pickers.
//   - the columns.
//   - the playing marker on Liked Music.
//   - the range of the rows in view.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	panel := layout.Rect{Col: 24, Row: 1, Width: fullWidth, Height: fullHeight}
	cv, spec, listed := drawPanel(t, r.s, boardLook(pal, "YouTube"))

	assert.True(t, listed)
	assert.Equal(t, title, spec.Title)
	assert.Equal(t, "14", spec.Count)
	assert.Equal(t, strings.Join(designtest.Region(t, "playlists-120x36.txt", &panel), "\n"), cv.Plain())

	albumsTop := designtest.Region(t, "albums-120x36-playing.txt", &panel)[0]
	top, _, _ := strings.Cut(cv.Plain(), "\n")

	// cellOf returns the cell of the toolbar in a top border.
	cellOf := func(row string) int { return len([]rune(row[:strings.Index(row, "≡")])) }
	assert.Equal(t, cellOf(albumsTop), cellOf(top), "the toolbar keeps its place")
}

// TestDrawZones covers the zones of the panel. The list has a row per playlist in view and the List
// and Grid buttons, and the grid has a card per playlist in view. The detail draws in place of the
// listing.
func TestDrawZones(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	look := boardLook(pal, "YouTube")

	cv, _, _ := drawPanel(t, r.s, look)
	list := zoneTags(cv)
	assert.True(t, list[rowZone{Index: 0}])
	assert.True(t, list[toggleZone{Grid: false}])
	assert.True(t, list[toggleZone{Grid: true}])

	r.s.grid.Key(keymap.ViewToggle, r.s.playlists)

	grid, spec, listed := drawPanel(t, r.s, look)
	assert.True(t, listed)
	assert.True(t, zoneTags(grid)[cardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")
	assert.Contains(t, grid.Plain(), "1,287 videos")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), spec.Toolbar[1].Style, "the Grid button is active")

	r.openAt(t, 0)

	open, spec, listed := drawPanel(t, r.s, look)
	assert.False(t, listed, "the open shows in place of the listing")
	assert.Empty(t, spec.Title)
	assert.Contains(t, open.Plain(), widget.BackHint)
}

// TestEnds covers the rows of the listing that show no playlist. Those are the loading row with the
// source's name, the row of a listing that has none, and the row that creates a playlist after the
// last of gofi's own.
func TestEnds(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	r := newRig(t, nil)
	r.s.source = "YouTube"
	build := func(playlist *catalog.Playlist) table.Row { return cardRow(playlist, &queue.Item{}, nil) }

	listing := ends(r.s)
	assert.Nil(t, listing.Last)
	assert.Equal(t, loadingCopy+"YouTube", listing.Loading)
	assert.Equal(t, noPlaylistsCopy, listing.Empty)

	rows := grid.Rows(r.s.playlists, 0, 5, build, listing, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, "◐ loading playlists from YouTube…", rowText(&rows[0]))

	_, gen := r.s.generation()
	r.s.playlists.Reset(r.s.SourceKey(), gen, func(context.Context, int, int) (catalog.Page[catalog.Playlist], error) {
		return catalog.Page[catalog.Playlist]{Items: nil, Total: 0}, nil
	}, catalog.Paging{})
	settle(t, r.s, r.s.playlists.Load(t.Context(), gen))

	rows = grid.Rows(r.s.playlists, 0, 5, build, listing, pal)
	require.Len(t, rows, 1)
	assert.Equal(t, noPlaylistsCopy, rowText(&rows[0]))

	r.s.creates = true
	require.NotNil(t, ends(r.s).Last)
	assert.Equal(t, newPlaylistRow(), *ends(r.s).Last)
}

// TestHead covers the top border of the Playlists panel, with its title, the room its count keeps,
// the pickers, and the button that shows.
func TestHead(t *testing.T) {
	t.Parallel()

	look := boardLook(designtest.Palette(t), "YouTube")

	assert.Equal(t, &grid.Head{Title: title, Menus: look.menus, CountCells: countCells, Grid: true},
		head(look, true))
}

// TestColumns covers the playlists table at the compact layout's width, beside the sidebar as the
// 120x36 board shows it, and at 200 columns.
//
// At 200 columns the playlists keep their four columns rather than the genre and added columns of
// the albums. The playlist and the owner never overlap the video count, and the length ends one
// cell before the border.
func TestColumns(t *testing.T) {
	t.Parallel()

	// tests lists the inside of the panel at each width, with the first column of each column by
	// title and the widths of the playlist and the owner.
	tests := []struct {
		cols                  map[string]int
		name                  string
		area                  layout.Rect
		nameWidth, ownerWidth int
	}{
		{
			name: "80 columns", area: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15},
			cols:      map[string]int{"Playlist": 3, "Owner": 38, "Videos": 61, "Length": 69},
			nameWidth: 33, ownerWidth: 21,
		},
		{
			name: "120 columns beside the sidebar", area: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			cols:      map[string]int{"Playlist": 27, "Owner": 67, "Videos": 101, "Length": 109},
			nameWidth: table.AlbumMaxWidth, ownerWidth: table.ArtistMaxWidth,
		},
		{
			name: "200 columns beside the Up next panel", area: layout.Rect{Col: 25, Row: 2, Width: 134, Height: 41},
			cols:      map[string]int{"Playlist": 27, "Owner": 67, "Videos": 141, "Length": 149},
			nameWidth: table.AlbumMaxWidth, ownerWidth: table.ArtistMaxWidth,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			columns := columnsOf(&tt.area, videosTitle)

			cols, widths := map[string]int{}, map[string]int{}
			for _, col := range columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
			}

			require.Len(t, columns, 4)
			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.nameWidth, widths["Playlist"])
			assert.Equal(t, tt.ownerWidth, widths["Owner"])
			assert.Less(t, cols["Owner"]+widths["Owner"], cols["Videos"], "the owner ends before the count")

			length := columns[3]
			assert.Equal(t, tt.area.Col+tt.area.Width-1, length.Col+length.Width,
				"the length ends one cell before the border")
		})
	}
}

// TestPlaylistRows covers a playlist's row in the table, with its video count in thousands and its
// length in hours.
//
// The row shows nothing where the count or the length is unknown. The test also covers the
// playlist's card in the grid, which counts its videos with their noun, the playing marker of both,
// and the mark of a playlist the user cannot change.
func TestPlaylistRows(t *testing.T) {
	t.Parallel()

	liked := playlists.YouTubePlaylistRows()[1]
	playing := queue.Item{Source: accounts.YouTubeKey, Ref: "v1", From: liked.Origin()}

	row := playlistRow(&liked, &playing)
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287", "96:14:37"}, row.Cells)
	assert.True(t, row.Playing)

	unknown := catalog.Playlist{Source: accounts.YouTubeKey, Ref: "PLx", Title: "Mix", Owner: ""}
	assert.Equal(t, []string{"Mix", "", "", ""}, playlistRow(&unknown, &playing).Cells)
	assert.False(t, playlistRow(&unknown, &playing).Playing)

	kinds := &accounts.Accounts{}

	card := cardRow(&liked, &queue.Item{}, kinds)
	assert.Equal(t, []string{"Liked Videos", "nick", "1,287 videos"}, card.Cells)
	assert.False(t, card.Playing)
	assert.True(t, cardRow(&liked, &playing, kinds).Playing)

	server := catalog.Playlist{Source: designtest.ServerKey, Ref: "pl-1", Title: "Focus", Owner: "nick", Count: 64}
	assert.Equal(t, "64 tracks", cardRow(&server, &queue.Item{}, kinds).Cells[2], "a server's playlist counts tracks")
	assert.Empty(t, playlistRow(&server, &playing).Tag, "a playlist the user can change has no mark")

	server.ReadOnly = true
	assert.Equal(t, "read-only", playlistRow(&server, &playing).Tag)
	assert.Equal(t, "read-only", cardRow(&server, &queue.Item{}, kinds).Cells[2], "the mark takes the count's place")

	server.Smart = true
	assert.Equal(t, "smart", playlistRow(&server, &playing).Tag)
}

// TestCountsAndLengths covers an unknown count and the count column's title for each kind of
// source, which the boards do not show.
func TestCountsAndLengths(t *testing.T) {
	t.Parallel()

	kinds := &accounts.Accounts{}

	assert.Empty(t, videosText(0))
	assert.Equal(t, "1,287", videosText(1287))
	assert.Equal(t, videosTitle, countTitle(accounts.YouTubeKey, kinds))
	assert.Equal(t, tracksTitle, countTitle(designtest.ServerKey, kinds))
	assert.Equal(t, tracksTitle, countTitle(accounts.SoundCloudKey, kinds), "SoundCloud counts tracks")
	assert.Equal(t, tracksTitle, countTitle(accounts.YouTubeKey, nil), "a kind that declares nothing counts tracks")
}

// TestSoundCloudRepostsRow covers the Reposts row of a SoundCloud account, whose track count and
// length SoundCloud does not give, so its Tracks and Length cells stay blank, while Likes shows the
// count SoundCloud gives.
func TestSoundCloudRepostsRow(t *testing.T) {
	t.Parallel()

	reposts := catalog.Playlist{
		Source: accounts.SoundCloudKey, Ref: "reposts", Title: "Reposts", Owner: "nick",
		Smart: false, ReadOnly: false,
	}
	assert.Equal(t, []string{"Reposts", "nick", "", ""}, playlistRow(&reposts, &queue.Item{}).Cells)

	likes := catalog.Playlist{
		Source: accounts.SoundCloudKey, Ref: "likes", Title: "Likes", Owner: "nick", Count: 286,
		Smart: false, ReadOnly: false,
	}
	assert.Equal(t, []string{"Likes", "nick", "286", ""}, playlistRow(&likes, &queue.Item{}).Cells)
}

// TestNewPlaylistRow covers the row that ends the list of gofi's own playlists, in text-dim.
func TestNewPlaylistRow(t *testing.T) {
	t.Parallel()

	row := newPlaylistRow()

	assert.Equal(t, []string{addto.NewPlaylistCopy}, row.Cells)
	assert.True(t, row.Pending)
	assert.False(t, row.Playing)
}

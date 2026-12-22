// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Board geometry of the main panels of the full layout and of the compact layout.
const (
	// sidebarWidth is the width of the full layout's sidebar, left of the main panel.
	sidebarWidth = 24
	// upNextWidth is the width of the Up next panel of wide windows, right of the main panel.
	upNextWidth = 40
	// boardHeight is the height of the full layout's main panel at 120x36.
	boardHeight = 29
	// compactHeight is the height of the compact layout's main panel at 80x24.
	compactHeight = 17
)

// noMarks marks no row as a favorite.
type noMarks struct{}

// The view reads its marks through view.Marks.
var _ view.Marks = noMarks{}

// tracksBoardArea is the area of the Tracks panel on the 120x36 board, the full layout's main
// panel. That is right of the sidebar and below the header.
var tracksBoardArea = layout.Rect{
	Col: sidebarWidth, Row: 1, Width: layout.FullMinWidth - sidebarWidth, Height: boardHeight,
}

// boardTrackView returns the Tracks view the 120x36 board shows. It lists the local files with the
// board's first page loaded, of a total of 8,412 tracks, and the cursor on Reckoner. gofi keeps
// favorites, and the top border offers their toggle.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
func boardTrackView(t *testing.T) *State {
	t.Helper()

	browser := &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}
	state, _, _ := newTestTracks(t, boardRows, trackSource(source.LocalKey, localName, browser))
	state.rt.Favorites, state.rt.Articles = listingTracks(t, source.LocalKey, 0, 0), catalog.DefaultArticles

	require.NotNil(t, openActive(state))
	require.Nil(t, state.land(&pageMsg{Err: nil, Key: source.LocalKey, Page: catalog.Page[catalog.Track]{Items: library.BoardTracks(), Total: library.TracksTotal}, Index: 0, Gen: 1}), "the rows around the cursor have loaded")

	state.list.Point(library.TracksCursor)

	return state
}

// tracksCanvas draws the Tracks panel alone on a canvas the size of area, with the panel filling
// it, while no track is a favorite.
//
// Parameters:
//   - t: the test.
//   - area: the panel's area.
//   - st: the playback state.
//   - state: the view.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func tracksCanvas(t *testing.T, area layout.Rect, st *playback.State, state *State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(area.Width, area.Height, pal.Base)
	frame := view.Frame{Playback: st, Marks: noMarks{}, Control: nil}

	state.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: area.Width, Height: area.Height}, &frame, pal)

	return cv
}

// Album reports that no album is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Album(*catalog.Album) bool { return false }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Artist(*catalog.Artist) bool { return false }

// Track reports that no track is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Track(*catalog.Track) bool { return false }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (noMarks) Queued(*queue.Item) bool { return false }

// emptyTracks returns a browser of a server that lists no tracks yet, for the views that take in
// their pages as a test says.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - source.Browser: the browser.
func emptyTracks(t *testing.T) source.Browser {
	t.Helper()

	return listingTracks(t, designtest.ServerKey, 0, 0)
}

// TestTracksMatchesDesign covers the Tracks panel reproducing the main panel of the 120x36
// Tracks board cell for cell:
//   - the count and both pickers in the top border.
//   - the columns.
//   - the playing marker on the local Dissolved Girl.
//   - the cut album names and the counter.
func TestTracksMatchesDesign(t *testing.T) {
	t.Parallel()

	want := designtest.Region(t, "tracks-120x36.txt", &tracksBoardArea)
	st := library.TracksPlayback()
	got := strings.Split(tracksCanvas(t, tracksBoardArea, &st, boardTrackView(t)).Plain(), "\n")

	require.Len(t, got, len(want))

	for row := range want {
		assert.Equal(t, want[row], got[row], "board row %d", tracksBoardArea.Row+row)
	}
}

// TestTracksColors covers the panel's styles from the 120x36 board:
//   - the accent title and dim count.
//   - the dim picker names, and the muted pickers and separator.
//   - the muted header.
//   - the playing title in the playing color.
//   - the title, artist, and album in the body text, with a muted length.
//   - the cursor row in the selection colors.
func TestTracksColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := library.TracksPlayback()
	rows := strings.Split(tracksCanvas(t, tracksBoardArea, &st, boardTrackView(t)).Render(), "\n")

	// tests lists a text of the panel, the panel row it is on, and the style it should have.
	tests := []struct {
		text  string
		style canvas.Style
		row   int
	}{
		{text: "Tracks", row: 0, style: pal.Style(theme.Accent, theme.Background, true)},
		{text: "8,412", row: 0, style: pal.Style(theme.TextDim, theme.Background, false)},
		{text: "source", row: 0, style: pal.Style(theme.TextDim, theme.Background, false)},
		{text: "Local ▾", row: 0, style: pal.Style(theme.TextMuted, theme.Background, false)},
		{text: "·", row: 0, style: pal.Style(theme.TextMuted, theme.Background, false)},
		{text: "sort", row: 0, style: pal.Style(theme.TextDim, theme.Background, false)},
		{text: "Artist ▾", row: 0, style: pal.Style(theme.TextMuted, theme.Background, false)},
		{text: "Title", row: 1, style: pal.Style(theme.TextMuted, theme.Background, true)},
		{text: "Length", row: 1, style: pal.Style(theme.TextMuted, theme.Background, true)},
		{text: "▶", row: 3, style: pal.Style(theme.Playing, theme.Background, false)},
		{text: "Dissolved Girl", row: 3, style: pal.Style(theme.Playing, theme.Background, true)},
		{text: "Massive Attack", row: 3, style: pal.Style(theme.Text, theme.Background, false)},
		{text: "Mezzanine", row: 3, style: pal.Style(theme.Text, theme.Background, false)},
		{text: "6:05", row: 3, style: pal.Style(theme.TextMuted, theme.Background, false)},
		{text: "Glory Box", row: 4, style: pal.Style(theme.Text, theme.Background, false)},
		{text: "Dummy", row: 4, style: pal.Style(theme.Text, theme.Background, false)},
		{text: "5:06", row: 4, style: pal.Style(theme.TextMuted, theme.Background, false)},
		{text: "Reckoner", row: 7, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "In Rainbows", row: 7, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "4:50", row: 7, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "1–25 of 8,412", row: 28, style: pal.Style(theme.TextDim, theme.Background, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestTracksPickedColors covers the 120x36 selection board's styles. The picked count is in the
// accent after a muted dot, the picked rows and their marks are in the accent, and the cursor row's
// mark is in the selection colors.
func TestTracksPickedColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := library.TracksPlayback()
	state := boardTrackView(t)

	state.list.Point(1)
	state.list.SelectKey(keymap.Select)
	state.list.ExtendTo(library.TracksCursor)

	rows := strings.Split(tracksCanvas(t, tracksBoardArea, &st, state).Render(), "\n")
	accent := pal.Style(theme.Accent, theme.Background, false)

	// tests lists a text of the panel, the panel row it is on, and the style it should have.
	tests := []struct {
		text  string
		style canvas.Style
		row   int
	}{
		{text: "4 selected", row: 0, style: accent},
		{text: "▎", row: 4, style: accent},
		{text: "Glory Box", row: 4, style: accent},
		{text: "Dummy", row: 4, style: accent},
		{text: "5:06", row: 4, style: accent},
		{text: "Midnight", row: 6, style: accent},
		{text: "▎", row: 7, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "Everything", row: 8, style: pal.Style(theme.Text, theme.Background, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestTrackPlayingMarker covers the playing marker showing only on the track that plays, from the
// source it plays from. It never shows on the same song in another source's list.
func TestTrackPlayingMarker(t *testing.T) {
	t.Parallel()

	st := library.TracksPlayback()
	playing, _ := st.NowPlaying()

	track := library.BoardTracks()[0]
	copied := track
	copied.Source = designtest.ServerKey

	assert.True(t, trackRow(&track, &playing).Playing, "the local Dissolved Girl plays")
	assert.False(t, trackRow(&copied, &playing).Playing, "the Navidrome copy is not the one playing")
	assert.False(t, trackRow(&library.BoardTracks()[1], &playing).Playing, "Glory Box is not playing")
}

// TestTrackColumns covers the columns at the widths of the compact layout, the 120x36 board, and
// the 200x50 board's main panel:
//   - the 120x36 board's places.
//   - the length ending one cell before the border.
//   - the text columns keeping their order without overlapping.
func TestTrackColumns(t *testing.T) {
	t.Parallel()

	// tests lists the panel width and, for the 120x36 board, where each column starts from the
	// panel's left border.
	tests := []struct {
		starts []int
		width  int
	}{
		{width: 80, starts: nil},
		{width: layout.FullMinWidth - sidebarWidth, starts: []int{3, 35, 60, 88}},
		{width: 200 - sidebarWidth - upNextWidth, starts: nil},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d wide", tt.width), func(t *testing.T) {
			t.Parallel()

			// The panel's left border is column 0.
			inside := layout.Rect{Col: 1, Row: 1, Width: tt.width - style.BorderCells, Height: 10}
			columns := columnsOf(&inside)
			require.Len(t, columns, 4)

			length := columns[3]
			assert.Equal(t, inside.Col+inside.Width-1, length.Col+length.Width, "the length ends a cell early")

			for i, col := range columns {
				assert.Positive(t, col.Width, "%s has room", col.Title)

				if i > 0 {
					prev := columns[i-1]
					assert.LessOrEqual(t, prev.Col+prev.Width+layout.Margin, col.Col, "%s follows %s", col.Title, prev.Title)
				}

				if tt.starts != nil {
					assert.Equal(t, tt.starts[i], col.Col, "%s starts where the board has it", col.Title)
				}
			}
		})
	}
}

// TestPanelOf covers the panel borders, which have the count of the listing, the pickers, and the
// visible range.
func TestPanelOf(t *testing.T) {
	t.Parallel()

	state := boardTrackView(t)
	menus := state.pickers.Segments(state.source, state.sortText(), 80, designtest.Palette(t))
	spec := panelOf(state, menus, 0, compactRows)

	assert.Equal(t, title, spec.Title)
	assert.Equal(t, menus, spec.Menus)
	assert.Equal(t, "8,412", spec.Count)
	assert.Equal(t, "1–13 of 8,412", spec.Footer)
}

// TestTracksNotes covers the panel's rows that show no track, drawn at 80x24:
//   - nothing before the view lists a source.
//   - the loading row while the first page loads.
//   - the dim ellipsis of a row still loading.
//   - the failure row after the rows that loaded.
//   - the note of a source that lists no tracks, with no count or counter.
func TestTracksNotes(t *testing.T) {
	t.Parallel()

	page := catalog.Page[catalog.Track]{Items: library.TrackListing(designtest.ServerKey, catalog.DefaultPageSize), Total: catalog.TotalUnknown}

	// tests lists the browser of the Navidrome server the view lists, or none for a lineup with no
	// source. Each case also gives the page the view takes in and the cursor. It gives the panel
	// rows to check with their text.
	tests := []struct {
		browser func(t *testing.T) source.Browser
		land    *pageMsg
		want    map[int]string
		name    string
		pos     paging.Position
	}{
		{
			name: "no source",
			want: map[int]string{
				0: "╭─ Tracks ─────────────────────────────────────────────────────────────────────╮",
				3: "│                                                                              │",
			},
		},
		{
			name:    "loading",
			browser: emptyTracks,
			want: map[int]string{
				0: "╭─ Tracks ──────────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				3: "│  ◐ loading tracks from Navidrome…                                            │",
			},
		},
		{
			name:    "rows loading",
			browser: emptyTracks,
			land:    &pageMsg{Err: nil, Key: designtest.ServerKey, Page: page, Index: 0, Gen: 1},
			pos:     paging.Position{Cursor: 99, Offset: 90, Free: false},
			want: map[int]string{
				0:  "╭─ Tracks 100+ ─────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				12: "│  Track 99                 Artist              Album                     3:00▐│",
				13: "│                                                                             ▐│",
				16: "╰───────────────────────────────────────────────────────────── 91–100 of 100+ ─╯",
			},
		},
		{
			name:    "failed",
			browser: emptyTracks,
			land:    &pageMsg{Err: errTrackLoad, Key: designtest.ServerKey, Page: page, Index: 0, Gen: 1},
			want:    map[int]string{3: "│  × load failed · ctrl+r                                                      │"},
		},
		{
			name:    "no tracks",
			browser: emptyTracks,
			land:    &pageMsg{Err: nil, Key: designtest.ServerKey, Page: catalog.Page[catalog.Track]{Items: nil, Total: 0}, Index: 0, Gen: 1},
			want: map[int]string{
				0: "╭─ Tracks 0 ────────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				3: "│  No tracks yet                                                               │",
				4: "│                                                                              │",
			},
		},
		{
			name: "lists no tracks",
			browser: func(t *testing.T) source.Browser {
				t.Helper()

				return sourcemocks.NewMockBrowser(t)
			},
			want: map[int]string{
				0:  "╭─ Tracks ──────────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				3:  "│  no track listing on Navidrome                                               │",
				16: "╰──────────────────────────────────────────────────────────────────────────────╯",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var srcs []source.Connection
			if tt.browser != nil {
				srcs = append(srcs, trackSource(designtest.ServerKey, serverName, tt.browser(t)))
			}

			state, _, _ := newTestTracks(t, compactRows, srcs...)

			// The view takes in the pages it requested only as the case says.
			_ = openActive(state)

			if tt.land != nil {
				require.Nil(t, state.land(tt.land))
			}

			// The cursor goes to its row, and a list that shows only the rows from the offset to
			// the cursor scrolls the offset to where the case puts it.
			state.list.Point(tt.pos.Cursor)

			if tt.pos.Offset > 0 {
				state.list.Resize(tt.pos.Cursor - tt.pos.Offset + 1)
			}

			area := layout.Rect{Col: 0, Row: 0, Width: 80, Height: compactHeight}
			rows := strings.Split(tracksCanvas(t, area, &playback.State{}, state).Plain(), "\n")

			for row, want := range tt.want {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}

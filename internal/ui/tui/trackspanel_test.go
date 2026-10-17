// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// tracksBoardArea is where the Tracks panel sits on the 120x36 board: the full layout's main
// panel.
var tracksBoardArea = layout.Rect{Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}

// boardTrackView returns the Tracks view the 120x36 board shows: the local files, with the
// board's first page landed, the total of 8,412 tracks and the cursor on Reckoner.
func boardTrackView(t *testing.T) *trackState {
	t.Helper()

	browser := &fakeTracks{
		Browser: sourcemocks.NewMockBrowser(t), err: nil, listing: boardTracks(), queries: nil, total: boardTrackTotal,
	}
	state, _, _ := newTestTracks(t, listRows(36), &bytes.Buffer{}, trackSource(sources.LocalKey, localName, browser))

	require.NotNil(t, state.open())
	require.Nil(t, state.land(&trackPageMsg{
		err: nil, key: sources.LocalKey, page: sources.Page[sources.Track]{Items: boardTracks(), Total: boardTrackTotal},
		index: 0, gen: 1,
	}), "the rows around the cursor have loaded")

	state.pos.Cursor = boardTrackCursor

	return state
}

// tracksCanvas draws the Tracks panel alone on a canvas the size of area, with the panel filling
// it.
func tracksCanvas(t *testing.T, area layout.Rect, st *playback.State, state *trackState) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	vw := view{tracks: state, sort: newSortMenu()}
	drawTracks(cv, &layout.Rect{Col: 0, Row: 0, Width: area.Width, Height: area.Height}, st, &vw, pal)

	return cv
}

// emptyTracks returns a browser of a server that lists no tracks yet, for the views whose pages
// land as a test says.
func emptyTracks(t *testing.T) sources.Browser {
	t.Helper()

	return listingTracks(t, boardServerKey, 0, 0)
}

// TestTracksMatchesDesign covers the Tracks panel reproducing the main panel of the 120x36
// Tracks board cell for cell: the count and both pickers in the top border, the columns, the
// playing marker on the local Dissolved Girl, the cut album names and the counter.
func TestTracksMatchesDesign(t *testing.T) {
	t.Parallel()

	want := frameRegion(t, "tracks-120x36.txt", &tracksBoardArea)
	st := tracksBoardPlayback()
	got := strings.Split(tracksCanvas(t, tracksBoardArea, &st, boardTrackView(t)).Plain(), "\n")

	require.Len(t, got, len(want))

	for row := range want {
		assert.Equal(t, want[row], got[row], "board row %d", tracksBoardArea.Row+row)
	}
}

// TestTracksColors covers the panel's styles from the 120x36 board: the accent title and dim
// count, the dim picker names and muted pickers and separator, the muted header, the playing
// title in the playing color, the title, artist and album in the body text with a muted length,
// and the cursor row in the selection colors.
func TestTracksColors(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := tracksBoardPlayback()
	rows := strings.Split(tracksCanvas(t, tracksBoardArea, &st, boardTrackView(t)).Render(), "\n")

	// tests lists a text of the panel, the panel row it is on and the style it should have.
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

			assert.Equal(t, styleCode(t, tt.style), styleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestTrackPlayingMarker covers the playing marker showing only on the track that plays, from
// the source it plays from, never on the same song in another source's list.
func TestTrackPlayingMarker(t *testing.T) {
	t.Parallel()

	st := tracksBoardPlayback()
	playing, _ := st.NowPlaying()

	track := boardTracks()[0]
	copied := track
	copied.Source = boardServerKey

	assert.True(t, trackTableRow(&track, &playing).Playing, "the local Dissolved Girl plays")
	assert.False(t, trackTableRow(&copied, &playing).Playing, "the Navidrome copy is not the one playing")
	assert.False(t, trackTableRow(&boardTracks()[1], &playing).Playing, "Glory Box is not playing")
}

// TestTrackColumns covers the columns at the widths of the compact layout, the 120x36 board and
// the 200x50 board's main panel: the 120x36 board's places, the length ending one cell before
// the border, and the text columns keeping their order without overlapping.
func TestTrackColumns(t *testing.T) {
	t.Parallel()

	// tests lists the panel width and, for the 120x36 board, where each column starts from the
	// panel's left border.
	tests := []struct {
		starts []int
		width  int
	}{
		{width: layout.CompactMinWidth, starts: nil},
		{width: layout.FullMinWidth - sidebarWidth, starts: []int{3, 35, 60, 88}},
		{width: 200 - sidebarWidth - upNextWidth, starts: nil},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d wide", tt.width), func(t *testing.T) {
			t.Parallel()

			// The panel's left border is column 0.
			inside := layout.Rect{Col: 1, Row: 1, Width: tt.width - style.BorderCells, Height: 10}
			columns := trackColumns(&inside)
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

// TestTracksPanelNarrow covers the top border of a panel narrower than the full layout's main
// panel: the pickers without their names, as the Albums panel shows them.
func TestTracksPanelNarrow(t *testing.T) {
	t.Parallel()

	spec := tracksPanel(boardTrackView(t), &view{}, layout.CompactMinWidth, 0, listRows(layout.CompactMinHeight), gofiPalette(t))

	texts := make([]string, 0, len(spec.Menus))
	for _, seg := range spec.Menus {
		texts = append(texts, seg.Text)
	}

	assert.Equal(t, []string{"Local ▾", " · ", "Artist ▾"}, texts)
	assert.Equal(t, "8,412", spec.Count)
	assert.Equal(t, "1–13 of 8,412", spec.Footer)
}

// TestTracksNotes covers the panel's rows that hold no track, drawn at 80x24: nothing before the
// view lists a source, the loading row while the first page loads, the dim ellipsis of a row
// still loading, the failure row after the rows that loaded, and the note of a source that lists
// no tracks, with no count or counter.
func TestTracksNotes(t *testing.T) {
	t.Parallel()

	page := sources.Page[sources.Track]{Items: trackListing(boardServerKey, paging.DefaultPageSize), Total: sources.TotalUnknown}

	// tests lists the browser of the Navidrome server the view lists, or none for a source set
	// that holds no source, the page that lands, the cursor, the panel rows to check and their
	// text.
	tests := []struct {
		browser func(t *testing.T) sources.Browser
		land    *trackPageMsg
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
			land:    &trackPageMsg{err: nil, key: boardServerKey, page: page, index: 0, gen: 1},
			pos:     paging.Position{Cursor: 99, Offset: 90},
			want: map[int]string{
				0:  "╭─ Tracks 100+ ─────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				12: "│  Track 99                 Artist              Album                     3:00 │",
				13: "│  …                                                                           │",
				16: "╰───────────────────────────────────────────────────────────── 91–100 of 100+ ─╯",
			},
		},
		{
			name:    "failed",
			browser: emptyTracks,
			land:    &trackPageMsg{err: errTrackLoad, key: boardServerKey, page: page, index: 0, gen: 1},
			want:    map[int]string{3: "│  × load failed · ctrl+r                                                      │"},
		},
		{
			name:    "no tracks",
			browser: emptyTracks,
			land: &trackPageMsg{
				err: nil, key: boardServerKey, page: sources.Page[sources.Track]{Items: nil, Total: 0}, index: 0, gen: 1,
			},
			want: map[int]string{
				0: "╭─ Tracks 0 ────────────────────────────────────────── Navidrome ▾ · Artist ▾ ─╮",
				3: "│  No tracks yet                                                               │",
				4: "│                                                                              │",
			},
		},
		{
			name: "lists no tracks",
			browser: func(t *testing.T) sources.Browser {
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

			var srcs []Source
			if tt.browser != nil {
				srcs = append(srcs, trackSource(boardServerKey, boardServerName, tt.browser(t)))
			}

			state, _, _ := newTestTracks(t, listRows(layout.CompactMinHeight), &bytes.Buffer{}, srcs...)

			// The pages the view asks for land only as the case says.
			_ = state.open()

			if tt.land != nil {
				require.Nil(t, state.land(tt.land))
			}

			state.pos = tt.pos

			area := layout.Rect{Col: 0, Row: 0, Width: layout.CompactMinWidth, Height: panelHeight(layout.CompactMinHeight)}
			rows := strings.Split(tracksCanvas(t, area, &playback.State{}, state).Plain(), "\n")

			for row, want := range tt.want {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	tuimocks "github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// The album detail board and the panel the view draws in on it.
const (
	// detailBoard is the frame of the album detail board.
	detailBoard = "album-detail-120x36.txt"
	// detailPanelCol is the left column of the album panel on the board.
	detailPanelCol = 24
	// detailPanelRow is the top row of the album panel on the board.
	detailPanelRow = 1
	// detailPanelWidth is the width of the album panel on the board.
	detailPanelWidth = 96
	// detailPanelHeight is the height of the album panel on the board.
	detailPanelHeight = 29
)

// detailPanelArea returns the album panel's area on the board.
func detailPanelArea() rect {
	return rect{col: detailPanelCol, row: detailPanelRow, width: detailPanelWidth, height: detailPanelHeight}
}

// detailBoardRows returns the rows of the album panel cut from the board's frame.
func detailBoardRows(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", detailBoard))
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	area := detailPanelArea()

	rows := make([]string, 0, area.height)
	for _, line := range lines[area.row : area.row+area.height] {
		rows = append(rows, string([]rune(line)[area.col:area.col+area.width]))
	}

	return rows
}

// detailBoardState returns the album detail as the board shows it: the album's tracks loaded and
// the cursor on Man Next Door.
func detailBoardState(t *testing.T) *albumDetailState {
	t.Helper()

	s := detailLoaded(t, tuimocks.NewMockControls(t), detailTrackRows(detailPanelHeight))
	s.pos.cursor = 6

	return s
}

// detailPlaying returns a playback state whose current item is the board's sixth track, Dissolved
// Girl, played from the source with key.
func detailPlaying(key string) playback.State {
	item := detailTracks()[5].Item()
	item.Source = key

	return playback.State{
		Queue:    []playback.Entry{{ID: 1, Item: item}},
		Current:  1,
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// detailCanvas draws s in a panel of the given size at the origin of a canvas that size.
func detailCanvas(t *testing.T, s *albumDetailState, st *playback.State, width, height int) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.base)
	area := rect{col: 0, row: 0, width: width, height: height}

	drawAlbumDetail(cv, &area, s, st, nil, &favoriteMarks{}, pal)

	return cv
}

// TestDrawAlbumDetailMatchesBoard covers the album panel reproducing the album detail board, cut
// from its frame: the art placeholder, the title with the back hint, the artist, the meta row,
// the buttons, the track table with the playing marker, and the count and length in the bottom
// border. It draws at the panel's offset in a 120x36 window, where every cell outside the panel
// stays blank, and at the origin of a canvas the panel's size.
func TestDrawAlbumDetailMatchesBoard(t *testing.T) {
	t.Parallel()

	want := detailBoardRows(t)
	st := detailPlaying(sources.LocalKey)
	s := detailBoardState(t)

	t.Run("at the origin", func(t *testing.T) {
		t.Parallel()

		got := detailCanvas(t, s, &st, detailPanelWidth, detailPanelHeight).Plain()

		assert.Equal(t, strings.Join(want, "\n"), got)
	})

	t.Run("at the board's offset", func(t *testing.T) {
		t.Parallel()

		pal := gofiPalette(t)
		cv := canvas.New(120, 36, pal.base)
		area := detailPanelArea()

		drawAlbumDetail(cv, &area, s, &st, nil, &favoriteMarks{}, pal)

		for row, line := range strings.Split(cv.Plain(), "\n") {
			cells := []rune(line)

			if row < area.row || row >= area.row+area.height {
				assert.Equal(t, strings.Repeat(" ", 120), line, "row %d", row)

				continue
			}

			assert.Equal(t, want[row-area.row], string(cells[area.col:area.col+area.width]), "row %d", row)
			assert.Equal(t, strings.Repeat(" ", area.col), string(cells[:area.col]), "row %d", row)
		}
	})
}

// TestDrawAlbumDetailStyles covers the colors the board gives each part of the panel. Each run
// of text is matched together with the style that starts it, so digits inside the escape
// sequences never match.
func TestDrawAlbumDetailStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := detailPlaying(sources.LocalKey)
	rows := strings.Split(detailCanvas(t, detailBoardState(t), &st, detailPanelWidth, detailPanelHeight).Render(), "\n")

	header := pal.style(theme.TextMuted, theme.Background, true)
	button := pal.style(theme.Text, theme.SurfaceAlt, false)
	edge := pal.style(theme.BorderFocus, theme.Background, false)

	// tests lists the runs on a row of the panel, each with the style the board draws it in.
	tests := []struct {
		name string
		want string
		row  int
	}{
		{"art placeholder", sgrOf(pal.art) + strings.Repeat(" ", detailArtCols) + sgrOf(pal.base) + " ", 2},
		{"title", sgrOf(pal.title) + "Mezzanine" + sgrOf(pal.base), 2},
		{"back hint", sgrOf(pal.dim) + detailBackHint, 2},
		{"artist", sgrOf(pal.accent) + "Massive Attack" + sgrOf(pal.base), 3},
		{"meta", sgrOf(pal.muted) + "1998  ·  Trip hop  ·  11 tracks  ·  63 min" + sgrOf(pal.base), 5},
		{"format", sgrOf(pal.dim) + "FLAC · 16-bit · 44.1 kHz" + sgrOf(pal.base), 6},
		{"play", sgrOf(pal.style(theme.AccentFg, theme.Accent, true)) + " " + glyphPlay + " Play " + sgrOf(pal.base), 8},
		{"shuffle", sgrOf(button) + " " + glyphShuffle + " Shuffle " + sgrOf(pal.base), 8},
		{"add", sgrOf(button) + " + Add to queue " + sgrOf(pal.base), 8},
		{"number header", sgrOf(header) + "#" + sgrOf(pal.base), 11},
		{"title header", sgrOf(header) + "Title" + sgrOf(pal.base), 11},
		{"length header", sgrOf(header) + "Length" + sgrOf(pal.base), 11},
		{"rule", sgrOf(pal.border) + strings.Repeat(glyphRule, 93) + sgrOf(pal.base) + " ", 12},
		{"number and track", sgrOf(pal.dim) + "1" + sgrOf(pal.text) + "  Angel ", 13},
		{"length", sgrOf(pal.muted) + "6:18" + sgrOf(pal.base), 13},
		{"marker", sgrOf(pal.style(theme.Playing, theme.Background, false)) + glyphPlaying + sgrOf(pal.base), 18},
		{"playing", sgrOf(pal.style(theme.Playing, theme.Background, true)) + "Dissolved Girl" + sgrOf(pal.base), 18},
		{"cursor", sgrOf(pal.cursor) + "   7  " + sgrOf(pal.cursorBold) + "Man Next Door" + sgrOf(pal.cursor), 19},
		{"cursor end", "5:55" + sgrOf(pal.base) + " " + sgrOf(edge) + edgeVertical, 19},
	}

	for _, tt := range tests {
		assert.Contains(t, rows[tt.row], tt.want, tt.name)
	}
}

// TestDrawAlbumDetailMarksOnlyThePlayingSource covers the playing marker showing only while the
// current item plays from the album's own source, even when another source holds a track with
// the same Ref.
func TestDrawAlbumDetailMarksOnlyThePlayingSource(t *testing.T) {
	t.Parallel()

	// tests lists the source the current item plays from and whether the row is marked.
	tests := []struct {
		name   string
		source string
		marked bool
	}{
		{"same source", sources.LocalKey, true},
		{"another source", "navidrome:3", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := detailPlaying(tt.source)
			rows := strings.Split(detailCanvas(t, detailBoardState(t), &st, 96, 29).Plain(), "\n")

			assert.Equal(t, tt.marked, strings.HasPrefix(rows[18], edgeVertical+glyphPlaying))
		})
	}
}

// TestDrawAlbumDetailNotes covers the row the track table shows while the tracks load and after
// they failed to, with the album's own count and length in the bottom border until the tracks
// land.
func TestDrawAlbumDetailNotes(t *testing.T) {
	t.Parallel()

	album := detailAlbum()
	waiting := newAlbumDetail(&album, tuimocks.NewMockControls(t), testCall(t))

	failed := newAlbumDetail(&album, tuimocks.NewMockControls(t), testCall(t))
	failed.err = errDetailGone

	// tests lists each state and the row below the table's rule.
	tests := []struct {
		state *albumDetailState
		name  string
		want  string
	}{
		{waiting, "loading", glyphLoading + loadingTracksCopy + glyphPending},
		{failed, "failed", glyphFailed + failedCopy + separator + refreshKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := playback.State{}
			rows := strings.Split(detailCanvas(t, tt.state, &st, 96, 29).Plain(), "\n")

			assert.Equal(t, "│      "+tt.want, strings.TrimRight(rows[13], " │"))
			assert.Equal(t, strings.Repeat(" ", 94), rows[14][len(edgeVertical):len(rows[14])-len(edgeVertical)])
			assert.Contains(t, rows[28], " 11 tracks · 63:23 ")
			assert.Contains(t, rows[5], "1998  ·  Trip hop  ·  11 tracks  ·  63 min")
			assert.Equal(t, "│"+strings.Repeat(" ", 94)+"│", rows[6], "no format before the tracks load")
		})
	}
}

// TestDrawAlbumDetailStaysInside covers the view drawing nothing outside its panel, from panels
// too low for any content to panels with a few tracks.
func TestDrawAlbumDetailStaysInside(t *testing.T) {
	t.Parallel()

	sizes := []struct {
		width  int
		height int
	}{
		{24, 6}, {24, 12}, {24, 14}, {40, 14}, {60, 20}, {80, 17},
	}

	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			st := detailPlaying(sources.LocalKey)
			cv := canvas.New(size.width+4, size.height+4, pal.base)
			area := rect{col: 2, row: 2, width: size.width, height: size.height}

			drawAlbumDetail(cv, &area, detailBoardState(t), &st, nil, &favoriteMarks{}, pal)

			for row, line := range strings.Split(cv.Plain(), "\n") {
				cells := []rune(line)
				inside := row >= area.row && row < area.row+area.height

				if !inside {
					assert.Equal(t, strings.Repeat(" ", len(cells)), line, "row %d", row)

					continue
				}

				assert.Equal(t, "  ", string(cells[:area.col]), "row %d", row)
				assert.Equal(t, "  ", string(cells[area.col+area.width:]), "row %d", row)
			}
		})
	}
}

// TestDetailTrackRows covers how many tracks fit in panels of the board's height and lower.
func TestDetailTrackRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 15, detailTrackRows(detailPanelHeight))
	assert.Equal(t, 1, detailTrackRows(15))
	assert.Equal(t, 0, detailTrackRows(14))
	assert.Equal(t, 0, detailTrackRows(3))
}

// TestDrawAlbumDetailNarrow covers the narrowest panel that shows the album, whose table keeps
// the number, one title cell and the length, and a panel one cell narrower, which stays empty
// inside its border.
func TestDrawAlbumDetailNarrow(t *testing.T) {
	t.Parallel()

	st := detailPlaying(sources.LocalKey)
	narrowest := minDetailWidth + borderCells

	rows := strings.Split(detailCanvas(t, detailBoardState(t), &st, narrowest, detailPanelHeight).Plain(), "\n")

	assert.Equal(t, "│   #  …  Length │", rows[11])
	assert.Equal(t, "│   1  …    6:18 │", rows[13])

	rows = strings.Split(detailCanvas(t, detailBoardState(t), &st, narrowest-1, detailPanelHeight).Plain(), "\n")

	for row := 1; row < detailPanelHeight-1; row++ {
		assert.Equal(t, "│"+strings.Repeat(" ", minDetailWidth-1)+"│", rows[row], "row %d", row)
	}
}

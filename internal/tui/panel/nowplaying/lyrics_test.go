// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// lyricsCanvas draws the view on its lyrics page alone on a canvas the size of its panel, holding
// shown.
//
// Parameters:
//   - t: the test.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//   - st: the playback state.
//   - shown: the lyrics.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func lyricsCanvas(t *testing.T, width, height int, st *playback.State, shown *words) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(width, height, pal.Base)
	page := State{page: pageLyrics, words: *shown, shown: true}
	look := extras{Cover: nil, Scrobble: nil, ServiceName: serviceName, Source: ""}

	draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, st, &page, &look, pal)

	return cv
}

// plainLyrics returns n lines of lyrics that are not synced, each with its number.
//
// Parameters:
//   - n: how many lines to return.
//
// Returns:
//   - catalog.Lyrics: the lyrics.
func plainLyrics(n int) catalog.Lyrics {
	lines := make([]catalog.LyricLine, 0, n)
	for i := range n {
		lines = append(lines, catalog.LyricLine{Text: "line " + strings.Repeat("x", i%3) + string(rune('a'+i%26))})
	}

	return catalog.Lyrics{Lines: lines, Synced: false}
}

// TestLyricsBoard covers the lyrics page against the main panel of the 120x36 lyrics board, cell
// for cell. It has the page buttons with Lyrics in use, the info lines, then the lyrics from three
// rows above the line sung at 2:07.
func TestLyricsBoard(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	shown := words{entry: 1, lyrics: designtest.BoardLyrics(), loaded: true}
	board := designtest.Region(t, "now-playing-120x36-lyrics.txt", &layout.Rect{
		Col: nowViewBoardCol, Row: nowViewBoardRow, Width: nowViewBoardWidth, Height: nowViewBoardHeight,
	})

	assert.Equal(t, board, strings.Split(lyricsCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st, &shown).Plain(), "\n"))
}

// TestLyricsStyles covers the line sung bold in the accent, the lines before it dim, and the lines
// after it in the text's style, and lyrics that are not synced all in the text's style.
func TestLyricsStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.NowPlayingState()
	shown := words{entry: 1, lyrics: designtest.BoardLyrics(), loaded: true}
	cv := lyricsCanvas(t, 96, 28, &st, &shown)

	assert.Equal(t, pal.AccentBold, cv.StyleAt(39, 10), "the line sung")
	assert.Equal(t, pal.Dim, cv.StyleAt(39, 9), "a line sung before")
	assert.Equal(t, pal.Text, cv.StyleAt(39, 11), "a line still to come")

	plain := words{entry: 1, lyrics: plainLyrics(4), loaded: true}
	cv = lyricsCanvas(t, 96, 28, &st, &plain)

	assert.Equal(t, pal.Text, cv.StyleAt(39, 7))
	assert.Equal(t, pal.Text, cv.StyleAt(39, 8))
}

// TestLyricsNotes covers the note the page shows while the lyrics load, when they did not load, and
// for a track without them, and the page with nothing playing, which shows the idle copy.
func TestLyricsNotes(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()

	// tests lists each state of the lyrics with the note shown.
	tests := []struct {
		// name names the case.
		name string
		// want is the note.
		want string
		// shown is the lyrics the view has for the track.
		shown words
	}{
		{name: "loading", shown: words{entry: 1, loaded: false}, want: "◐ loading lyrics"},
		{name: "failed", shown: words{entry: 1, loaded: true, err: errLyrics}, want: "× lyrics did not load"},
		{name: "none", shown: words{entry: 1, loaded: true}, want: "No lyrics for this track"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := strings.Split(lyricsCanvas(t, 96, 28, &st, &tt.shown).Plain(), "\n")
			assert.Equal(t, tt.want, nowViewWords(rows[7]))
		})
	}

	idle := playback.State{}
	rows := strings.Split(lyricsCanvas(t, 96, 28, &idle, &words{}).Plain(), "\n")
	assert.Empty(t, nowViewWords(rows[7]), "nothing playing shows no note")
}

// TestRowsOf covers lines wrapped to the page's width, each piece with the index of its line,
// and a break between verses taking one blank row.
func TestRowsOf(t *testing.T) {
	t.Parallel()

	lyrics := catalog.Lyrics{Lines: []catalog.LyricLine{
		{Text: "under the pale lamp", Start: 0}, {Text: "", Start: 0}, {Text: "of the station", Start: 0},
	}, Synced: false}

	assert.Equal(t, []lyricRow{
		{text: "under the", line: 0},
		{text: "pale lamp", line: 0},
		{text: "", line: 1},
		{text: "of the", line: 2},
		{text: "station", line: 2},
	}, rowsOf(&lyrics, 10))
}

// TestLyricsTop covers the first row shown:
//   - three rows above the line sung.
//   - the top, before the first line and for a line near it.
//   - the row that keeps the end of the lyrics at the page's bottom.
//   - the row that lyrics that are not synced scroll to.
func TestLyricsTop(t *testing.T) {
	t.Parallel()

	rows := make([]lyricRow, 0, 30)
	for i := range 30 {
		rows = append(rows, lyricRow{text: "x", line: i})
	}

	assert.Equal(t, 7, lyricsTop(rows, 10, 0, 10), "three rows above the line sung")
	assert.Zero(t, lyricsTop(rows, 2, 0, 10), "a line near the top")
	assert.Zero(t, lyricsTop(rows, -1, 0, 10), "before the first line")
	assert.Equal(t, 20, lyricsTop(rows, 29, 0, 10), "the end stays at the bottom")
	assert.Equal(t, 5, lyricsTop(rows, -1, 5, 10), "where the lyrics scroll to")
	assert.Zero(t, lyricsTop(rows[:4], -1, 3, 10), "lyrics shorter than the page")

	synced := designtest.BoardLyrics()
	require.Equal(t, 14, synced.LineAt(2*time.Minute+7*time.Second))
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// artistsPanelRows draws the Artists panel at 120x36 with nothing playing and returns its plain
// rows.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//
// Returns:
//   - []string: the rows of the panel.
func artistsPanelRows(t *testing.T, s *State) []string {
	t.Helper()

	var st playback.State

	return strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
}

// TestArtistsNotes covers the lines that hold no row: the loading note while the first page of
// artists loads, the failure note where it failed, and the note for a source that cannot list
// its artists.
func TestArtistsNotes(t *testing.T) {
	t.Parallel()

	loading, _ := newArtistsTest(t, boardRows, designtest.ArtistsBoard())
	openActive(loading)

	failed, _ := newArtistsTest(t, boardRows, &designtest.ArtistsBrowser{
		Err: errWindowLoad, ArtistList: nil, AlbumLists: nil, TrackLists: nil, ArtistQueries: nil,
		AlbumQueries: nil, TrackRefs: nil, Total: 0,
	})
	settleArtists(t, failed, openActive(failed))

	unlisted, _ := newArtistsTest(t, boardRows, &albumsBrowser{queries: nil})
	openActive(unlisted)

	// tests lists a view and the start of the first line of its Artists column.
	tests := []struct {
		name string
		s    *State
		line string
	}{
		{name: "loading", s: loading, line: "│ ◐ loading artists…       │"},
		{name: "failed", s: failed, line: "│ × load failed · ctrl+r   │"},
		{name: "unlisted", s: unlisted, line: "│ no artist list           │"},
	}

	for _, tt := range tests {
		rows := artistsPanelRows(t, tt.s)
		assert.True(t, strings.HasPrefix(rows[3], tt.line), "%s: %q", tt.name, rows[3])
	}
}

// TestArtistsColumnNotes covers the Albums and Tracks columns saying what loads and what failed,
// and a note cut to its column.
func TestArtistsColumnNotes(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	s.tracksDone = false
	rows := artistsPanelRows(t, s)
	assert.Contains(t, rows[3], "1991 │ ◐ loading tracks…")

	s.tracksDone, s.tracksErr = true, errWindowLoad
	rows = artistsPanelRows(t, s)
	assert.Contains(t, rows[3], "1991 │ × load failed · ctrl+r")

	files.AlbumLists["artist-14"] = nil
	s.albums.Reset()
	s.albums.Missing(0, s.rows)
	rows = artistsPanelRows(t, s)
	assert.Contains(t, rows[3], "│ ◐ loading albums…")

	pal := designtest.Palette(t)
	cv := canvas.New(12, 1, pal.Base)
	drawNote(cv, 1, 0, 10, noteOf(gapFailed, "", pal))
	assert.Equal(t, " × load fa… ", cv.Plain())
	assert.Nil(t, noteOf(gapNone, "", pal))
}

// TestArtistsWindowLines covers a paged column's lines: loaded rows, dim ellipses for rows still
// loading, the failure note where a page failed, and nothing past the end.
func TestArtistsWindowLines(t *testing.T) {
	t.Parallel()

	line := func(artist *sources.Artist) columnLine {
		return columnLine{cells: []string{artist.Name}, gap: gapNone, playing: false, pending: false}
	}
	page := sources.Page[sources.Artist]{Items: designtest.ArtistsBoard().ArtistList[:paging.DefaultPageSize], Total: 250}

	win := paging.NewWindow[sources.Artist](paging.DefaultPageSize)
	win.Request(0)
	win.Store(0, page)

	lines := windowLines(win, paging.DefaultPageSize-1, 3, line)
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"Artist 99"}, lines[0].cells)
	assert.True(t, lines[1].pending)
	assert.Equal(t, []string{style.GlyphPending}, lines[2].cells)

	win.Request(1)
	win.Fail(1, errWindowLoad)

	lines = windowLines(win, paging.DefaultPageSize-1, 3, line)
	require.Len(t, lines, 2)
	assert.Equal(t, gapFailed, lines[1].gap)

	assert.Empty(t, windowLines(win, 250, 3, line), "rows past the end stay blank")
	assert.Equal(t, gapLoading, windowLines(paging.NewWindow[sources.Artist](0), 0, 3, line)[0].gap)
}

// TestArtistsStyle covers the style of each kind of value on each kind of line.
func TestArtistsStyle(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	plain := columnLine{cells: nil, gap: gapNone, playing: false, pending: false}
	playing := columnLine{cells: nil, gap: gapNone, playing: true, pending: false}
	pending := columnLine{cells: nil, gap: gapNone, playing: false, pending: true}

	// tests lists a value on a line and the colors and weight it takes.
	tests := []struct {
		name   string
		line   *columnLine
		kind   cellKind
		mark   highlight
		fg, bg theme.Token
		bold   bool
	}{
		{"plain name", &plain, cellPrimary, markPlain, theme.Text, theme.Background, false},
		{"plain year", &plain, cellMuted, markPlain, theme.TextMuted, theme.Background, false},
		{"pending", &pending, cellPrimary, markPlain, theme.TextDim, theme.Background, false},
		{"playing", &playing, cellPrimary, markPlain, theme.Playing, theme.Background, true},
		{"playing number", &playing, cellNumber, markPlain, theme.Playing, theme.Background, false},
		{"trail name", &plain, cellPrimary, markTrail, theme.Text, theme.SurfaceAlt, true},
		{"trail year", &plain, cellMuted, markTrail, theme.TextMuted, theme.SurfaceAlt, false},
		{"selected", &playing, cellPrimary, markSelected, theme.SelectionFg, theme.SelectionBg, true},
		{"selected year", &plain, cellMuted, markSelected, theme.SelectionFg, theme.SelectionBg, false},
	}

	for _, tt := range tests {
		assert.Equal(t, pal.Style(tt.fg, tt.bg, tt.bold), cellStyle(tt.kind, tt.line, tt.mark, pal), tt.name)
	}
}

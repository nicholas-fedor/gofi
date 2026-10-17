// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
func artistsPanelRows(t *testing.T, s *artistsState) []string {
	t.Helper()

	var st playback.State

	return strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
}

// TestArtistsNotes covers the lines that hold no row: the loading note while the first page of
// artists loads, the failure note where it failed, and the note for a source that cannot list
// its artists.
func TestArtistsNotes(t *testing.T) {
	t.Parallel()

	loading, _ := newArtistsTest(t, artistsRows(36), artistsBoardBrowser())
	loading.open()

	failed, _ := newArtistsTest(t, artistsRows(36), &artistsBrowser{
		err: errWindowLoad, artists: nil, albums: nil, tracks: nil, artistQueries: nil, albumQueries: nil,
		trackRefs: nil, total: 0,
	})
	settleArtists(t, failed, failed.open())

	unlisted, _ := newArtistsTest(t, artistsRows(36), listingBrowser(sources.LocalKey, 1, 1))
	unlisted.open()

	// tests lists a view and the start of the first line of its Artists column.
	tests := []struct {
		name string
		s    *artistsState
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

	files.albums["artist-14"] = nil
	s.albums.Reset()
	s.albums.Missing(0, s.rows)
	rows = artistsPanelRows(t, s)
	assert.Contains(t, rows[3], "│ ◐ loading albums…")

	pal := gofiPalette(t)
	cv := canvas.New(12, 1, pal.Base)
	drawArtistsNote(cv, 1, 0, 10, artistsNote(artistsGapFailed, "", pal))
	assert.Equal(t, " × load fa… ", cv.Plain())
	assert.Nil(t, artistsNote(artistsNoGap, "", pal))
}

// TestArtistsWindowLines covers a paged column's lines: loaded rows, dim ellipses for rows still
// loading, the failure note where a page failed, and nothing past the end.
func TestArtistsWindowLines(t *testing.T) {
	t.Parallel()

	line := func(artist *sources.Artist) artistsLine {
		return artistsLine{cells: []string{artist.Name}, gap: artistsNoGap, playing: false, pending: false}
	}
	page := sources.Page[sources.Artist]{Items: artistsBoardBrowser().artists[:paging.DefaultPageSize], Total: 250}

	win := paging.NewWindow[sources.Artist](paging.DefaultPageSize)
	deliver(win, 0, page)

	lines := artistsWindowLines(win, paging.DefaultPageSize-1, 3, line)
	require.Len(t, lines, 3)
	assert.Equal(t, []string{"Artist 99"}, lines[0].cells)
	assert.True(t, lines[1].pending)
	assert.Equal(t, []string{style.GlyphPending}, lines[2].cells)

	win.Request(1)
	win.Fail(1, errWindowLoad)

	lines = artistsWindowLines(win, paging.DefaultPageSize-1, 3, line)
	require.Len(t, lines, 2)
	assert.Equal(t, artistsGapFailed, lines[1].gap)

	assert.Empty(t, artistsWindowLines(win, 250, 3, line), "rows past the end stay blank")
	assert.Equal(t, artistsGapLoading, artistsWindowLines(paging.NewWindow[sources.Artist](0), 0, 3, line)[0].gap)
}

// TestArtistsStyle covers the style of each kind of value on each kind of line.
func TestArtistsStyle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	plain := artistsLine{cells: nil, gap: artistsNoGap, playing: false, pending: false}
	playing := artistsLine{cells: nil, gap: artistsNoGap, playing: true, pending: false}
	pending := artistsLine{cells: nil, gap: artistsNoGap, playing: false, pending: true}

	// tests lists a value on a line and the colors and weight it takes.
	tests := []struct {
		name   string
		line   *artistsLine
		kind   artistsCellKind
		mark   artistsHighlight
		fg, bg theme.Token
		bold   bool
	}{
		{"plain name", &plain, artistsCellPrimary, artistsPlain, theme.Text, theme.Background, false},
		{"plain year", &plain, artistsCellMuted, artistsPlain, theme.TextMuted, theme.Background, false},
		{"pending", &pending, artistsCellPrimary, artistsPlain, theme.TextDim, theme.Background, false},
		{"playing", &playing, artistsCellPrimary, artistsPlain, theme.Playing, theme.Background, true},
		{"playing number", &playing, artistsCellNumber, artistsPlain, theme.Playing, theme.Background, false},
		{"trail name", &plain, artistsCellPrimary, artistsTrail, theme.Text, theme.SurfaceAlt, true},
		{"trail year", &plain, artistsCellMuted, artistsTrail, theme.TextMuted, theme.SurfaceAlt, false},
		{"selected", &playing, artistsCellPrimary, artistsSelected, theme.SelectionFg, theme.SelectionBg, true},
		{"selected year", &plain, artistsCellMuted, artistsSelected, theme.SelectionFg, theme.SelectionBg, false},
	}

	for _, tt := range tests {
		assert.Equal(t, pal.Style(tt.fg, tt.bg, tt.bold), artistsStyle(tt.kind, tt.line, tt.mark, pal), tt.name)
	}
}

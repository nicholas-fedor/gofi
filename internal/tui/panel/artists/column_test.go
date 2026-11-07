// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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

// TestArtistsNotes covers the lines that hold no row:
//   - the loading note while the first page of artists loads.
//   - the failure note where it failed.
//   - the note for a source that cannot list its artists.
func TestArtistsNotes(t *testing.T) {
	t.Parallel()

	loading, _ := newArtistsTest(t, boardRows, library.ArtistsBoard())
	openActive(loading)

	failed, _ := newArtistsTest(t, boardRows, &library.ArtistsBrowser{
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
	s.albums.Reset(s.albums.Key(), s.albums.Gen(), func(context.Context, int, int) (catalog.Page[catalog.Album], error) {
		return catalog.Page[catalog.Album]{}, nil
	})
	_ = s.albums.Load(t.Context(), s.albums.Gen())
	rows = artistsPanelRows(t, s)
	assert.Contains(t, rows[3], "│ ◐ loading albums…")

	pal := designtest.Palette(t)
	cv := canvas.New(12, 1, pal.Base)
	drawNote(cv, 1, 0, 10, noteOf(gapFailed, "", pal))
	assert.Equal(t, " × load fa… ", cv.Plain())
	assert.Nil(t, noteOf(gapNone, "", pal))
}

// TestArtistsListGaps covers the lines a paged column shows where it has no row of its own:
//   - the loading note.
//   - the failure note.
//   - a dim ellipsis for a row still loading.
//   - no line for a listing that holds nothing.
func TestArtistsListGaps(t *testing.T) {
	t.Parallel()

	assert.Equal(t, gapLoading, listGaps.Loading.gap)
	assert.Equal(t, gapFailed, listGaps.Failed.gap)
	assert.Equal(t, []string{style.GlyphPending}, listGaps.Pending.cells)
	assert.True(t, listGaps.Pending.pending)
	assert.Empty(t, listGaps.Empty)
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

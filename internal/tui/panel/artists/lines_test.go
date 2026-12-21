// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
)

// TestArtistsWithoutArtists covers a source that has loaded its artists and has none.
//
// The Artists column shows one dim row that says so, in place of a blank column. Every header
// counts its column, so the Albums and Tracks headers show 0 as the Artists one does.
func TestArtistsWithoutArtists(t *testing.T) {
	t.Parallel()

	empty := &library.ArtistsBrowser{
		Err: nil, ArtistList: nil, AlbumLists: map[string][]catalog.Album{}, TrackLists: map[string][]catalog.Track{},
		ArtistQueries: nil, AlbumQueries: nil, TrackRefs: nil, Total: 0,
	}
	s, _ := newArtistsTest(t, boardRows, empty)
	settleArtists(t, s, openActive(s))

	require.True(t, s.noArtists())

	lines := s.artistLines(0, 10)
	require.Len(t, lines, 1)
	assert.Equal(t, column.GapEmpty, lines[0].Gap)

	var st playback.State

	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
	assert.True(t, strings.HasPrefix(rows[3], "│ No artists yet           │"), rows[3])

	albums, albumRows := s.albumLines(0, 10)
	assert.Equal(t, "0", albums)
	assert.Empty(t, albumRows)

	tracks, trackRows := s.trackLines(0, 10, nil, &queue.Item{})
	assert.Equal(t, "0", tracks)
	assert.Empty(t, trackRows)
}

// TestArtistsEmptyCountWhileListing covers the Albums and Tracks headers while the artists still
// load or once some have loaded, which count nothing until a pick fills their column.
func TestArtistsEmptyCountWhileListing(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	s, _ := newArtistsTest(t, boardRows, files)

	assert.Empty(t, s.emptyCount(), "before the view opens")

	openActive(s)
	assert.False(t, s.noArtists(), "while the first page loads")
	assert.Empty(t, s.emptyCount())

	board, _, _ := artistsBoardState(t)
	assert.False(t, board.noArtists())
	assert.Empty(t, board.emptyCount())
}

// TestMarkLines covers the favorite's mark in each column's marker cell:
//   - in the accent, or in the selection's text on the cursor row of the column in focus.
//   - the playing track shows the playing marker in place of the mark.
//   - no mark for a row not loaded or a column the view does not have.
func TestMarkLines(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	favs := favoriteRefs{}
	for artist := range s.artists.All() {
		favs[artist.Ref] = true
	}

	for album := range s.albums.All() {
		favs[album.Ref] = true
	}

	pal := designtest.Palette(t)
	st := playback.State{
		Queue: []queue.Entry{{Item: queue.ItemOf(s.tracks[5]), ID: 1}}, Current: 1, Status: playback.StatusPlaying,
	}

	cv := artistsCanvasWith(t, s, &st, favs)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, rows[3], "│*Blue Lines")
	assert.Contains(t, rows[5], "│*Mezzanine")
	assert.Contains(t, rows[8], "│▶ 6")
	mark := len([]rune(rows[5][:strings.Index(rows[5], "*Mezzanine")]))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(mark, 5),
		"the cursor row of the column in focus marks in the selection's text")

	assert.False(t, s.favored(pane(9), 0, favs))
	assert.False(t, s.favored(paneTracks, len(s.tracks), favs))
}

// TestArtistsPanelNotes covers the notes the Artists view's columns show in place of their rows:
//   - the loading note while the first page of artists loads.
//   - the failure note where it failed.
//   - the note for a source that cannot list its artists.
//   - the Tracks column's loading and failure notes, and the Albums column's loading note, beside
//     the column left of each.
func TestArtistsPanelNotes(t *testing.T) {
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

	var st playback.State

	for _, tt := range tests {
		rows := strings.Split(artistsCanvas(t, tt.s, &st).Plain(), "\n")
		assert.True(t, strings.HasPrefix(rows[3], tt.line), "%s: %q", tt.name, rows[3])
	}

	s, _, files := artistsBoardState(t)

	s.tracksDone = false
	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
	assert.Contains(t, rows[3], "1991 │ ◐ loading tracks…")

	s.tracksDone, s.tracksErr = true, errWindowLoad
	rows = strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
	assert.Contains(t, rows[3], "1991 │ × load failed · ctrl+r")

	files.AlbumLists["artist-14"] = nil
	s.albums.Reset(s.albums.Key(), s.albums.Gen(), func(context.Context, int, int) (catalog.Page[catalog.Album], error) {
		return catalog.Page[catalog.Album]{}, nil
	}, catalog.Paging{})
	_ = s.albums.Load(t.Context(), s.albums.Gen())
	rows = strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")
	assert.Contains(t, rows[3], "│ ◐ loading albums…")
}

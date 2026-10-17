// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// searchMarkCol is the cell of the Search view's gutter at 120 columns, right against the
// titles, where the board marks the favorites.
const searchMarkCol = 25

// favSearchRig returns the lists rig with the search for boards landed, the local files finding
// the Search board's artist, albums and tracks, and the results in focus on the artist.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
//   - sources.Results: what the local files found.
func favSearchRig(t *testing.T) (*listsRig, sources.Results) {
	t.Helper()

	r := newListsRig(t)
	found := boardResults()

	src, ok := r.m.lineup.byKey(sources.LocalKey)
	require.True(t, ok)

	searcher, ok := src.Searcher.(*fakeSearcher)
	require.True(t, ok)

	searcher.reply = answerWith(0, found, nil)

	searched(t, r.m, "boards")
	r.key(t, keymap.Down)
	require.False(t, r.m.view.typing)

	line, ok := r.m.view.search.selected()
	require.True(t, ok)
	require.Equal(t, kindArtist, line.kind)

	return r, found
}

// searchMark returns the gutter cell of the Search view's row that shows a title.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - title: the row's title.
//
// Returns:
//   - string: the cell.
func searchMark(t *testing.T, m *Model, title string) string {
	t.Helper()

	for _, row := range splitFrame(m) {
		if cells := []rune(row); len(cells) > searchMarkCol && strings.HasPrefix(string(cells[searchMarkCol+1:]), title) {
			return string(cells[searchMarkCol])
		}
	}

	require.Failf(t, "no row", "the Search view shows no row of %s", title)

	return ""
}

// TestSearchFavorite covers the favorite key in the Search view's results: on the artist, which
// marks the artist with no mark in the results, on an album and on a track, which marks them in
// their gutter, and again, which unmarks the track.
func TestSearchFavorite(t *testing.T) {
	t.Parallel()

	r, found := favSearchRig(t)

	r.key(t, "*")
	assert.True(t, r.m.view.marks.is(artistMark(&found.Artists[0])))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Boards of Canada")
	assert.Equal(t, " ", searchMark(t, r.m, "Boards of Canada"), "the results mark no artist")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.True(t, r.m.view.marks.is(albumMark(&found.Albums[0])))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Albums[0].Title))

	assert.Equal(t, r.m.palette.Cursor.FG, cellStyle(r.m, found.Albums[0].Title).FG,
		"the cursor row's mark takes the selection text")

	for range len(found.Albums) {
		r.key(t, keymap.Down)
	}

	line, ok := r.m.view.search.selected()
	require.True(t, ok)
	require.Equal(t, kindTrack, line.kind)

	track := found.Tracks[line.index]

	r.key(t, "*")
	assert.True(t, r.m.view.marks.track(&track))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, track.Title))

	r.key(t, keymap.Up)
	assert.Equal(t, r.m.palette.Accent.FG, cellStyle(r.m, track.Title).FG, "a mark away from the cursor is the accent")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.False(t, r.m.view.marks.track(&track))
	assert.Equal(t, " ", searchMark(t, r.m, track.Title))
}

// TestSearchFavoriteTyping covers the favorite and add to playlist keys while the search input has
// focus, which type into the query.
func TestSearchFavoriteTyping(t *testing.T) {
	t.Parallel()

	r, _ := favSearchRig(t)

	r.key(t, keymap.Esc)
	require.True(t, r.m.view.typing)

	r.key(t, "*")
	r.key(t, keymap.AddTo)

	assert.Equal(t, "boards*P", r.m.view.search.query)
	assert.False(t, r.m.view.addTo.open)
	assert.Empty(t, toastTitles(r.m))
}

// TestSearchAddTo covers the add to playlist key in the Search view's results: the artist opens
// no menu, an album opens the menu with all its tracks, which takes the keys while it shows so
// the results' cursor stays, and a track opens it with the track.
func TestSearchAddTo(t *testing.T) {
	t.Parallel()

	r, found := favSearchRig(t)
	r.files.tracks = detailTracks()

	_, err := r.own.Create(t.Context(), "Late Night")
	require.NoError(t, err)

	r.key(t, keymap.AddTo)
	assert.False(t, r.m.view.addTo.open, "an artist opens no menu")

	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)
	require.True(t, r.m.view.addTo.open)
	assert.True(t, r.m.view.addTo.request.album)
	assert.Equal(t, found.Albums[0].Title, r.m.view.addTo.request.title)
	assert.Contains(t, plainFrame(r.m), addToTitle, "the menu shows over the results")

	before := r.m.view.search.cursor

	r.key(t, "j")
	assert.Equal(t, 1, r.m.view.addTo.cursor, "the menu takes the keys")
	assert.Equal(t, before, r.m.view.search.cursor)

	r.key(t, keymap.Esc)
	require.False(t, r.m.view.addTo.open)
	assert.False(t, r.m.view.typing, "esc closes the menu alone")

	// The board's frame shows five of the six albums, so five rows lead to the first track.
	for range len(found.Albums) - 1 {
		r.key(t, keymap.Down)
	}

	r.key(t, keymap.AddTo)
	require.True(t, r.m.view.addTo.open)
	assert.False(t, r.m.view.addTo.request.album)
	assert.Equal(t, found.Tracks[0].Title, r.m.view.addTo.request.title)
}

// TestSearchPlaylistRow covers a playlist found by a search, on which neither the favorite key
// nor the add to playlist key does anything.
func TestSearchPlaylistRow(t *testing.T) {
	t.Parallel()

	s := &searchState{
		groups: []searchGroup{{
			source: search.Participant{Key: "youtube", Name: "YouTube"}, status: searchDone,
			results: sources.Results{Playlists: []sources.Playlist{{Source: "youtube", Ref: "PL1", Title: "Bristol"}}},
		}},
		cursor: searchPick{key: "youtube", kind: kindPlaylist, index: 0},
	}

	_, ok := s.actionRow()
	assert.False(t, ok)

	line := searchLine{group: 0, index: 0, what: lineItem, kind: kindPlaylist}
	assert.False(t, searchFavorite(s, &line, &favoriteMarks{}))
}

// TestSearchKeys covers the keys the Search view asks about while it shows: its albums and
// tracks, and none while it is closed.
func TestSearchKeys(t *testing.T) {
	t.Parallel()

	found := boardResults()
	vw := view{search: &searchState{groups: []searchGroup{{results: found, status: searchDone}}}}

	assert.Empty(t, vw.searchKeys(nil))

	vw.searching = true
	keys := vw.searchKeys(nil)

	assert.Len(t, keys, len(found.Albums)+len(found.Tracks))
	assert.Contains(t, keys, albumMark(&found.Albums[0]))
	assert.Contains(t, keys, trackMark(found.Tracks[0].Source, found.Tracks[0].Ref))
	assert.NotContains(t, keys, favorites.Key{Source: sources.LocalKey, Ref: found.Artists[0].Ref, Kind: favorites.KindArtist})
}

// cellStyle returns the style of the cell left of a title in the model's frame, the Search
// view's gutter.
//
// Parameters:
//   - m: the model.
//   - title: the title.
//
// Returns:
//   - canvas.Style: the cell's style.
func cellStyle(m *Model, title string) canvas.Style {
	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)

	for row, line := range strings.Split(frame.Plain(), "\n") {
		if cells := []rune(line); len(cells) > searchMarkCol && strings.HasPrefix(string(cells[searchMarkCol+1:]), title) {
			return frame.StyleAt(searchMarkCol, row)
		}
	}

	return canvas.Style{}
}

// TestSearchMarksLoad covers the Search view asking which of its results are favorites as they
// land: an album and a track marked before the search show their marks in the gutter, and the
// artist and the other rows show none.
func TestSearchMarksLoad(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	found := boardResults()

	r.favor(t, favorites.FromAlbum(&found.Albums[2]))

	item := found.Tracks[0].Item()
	fav, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)
	r.favor(t, favorites.FromArtist(&found.Artists[0]))

	src, ok := r.m.lineup.byKey(sources.LocalKey)
	require.True(t, ok)

	searcher, ok := src.Searcher.(*fakeSearcher)
	require.True(t, ok)

	searcher.reply = answerWith(0, found, nil)
	searched(t, r.m, "boards")

	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Albums[2].Title))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Tracks[0].Title))
	assert.Equal(t, " ", searchMark(t, r.m, found.Albums[0].Title))
	assert.Equal(t, " ", searchMark(t, r.m, "Boards of Canada"), "the results mark no artist")
}

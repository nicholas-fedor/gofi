// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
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
//   - media.Results: what the local files found.
func favSearchRig(t *testing.T) (*listsRig, media.Results) {
	t.Helper()

	r := newListsRig(t)
	found := designtest.SearchResults()

	src, ok := r.m.lineup.byKey(sources.LocalKey)
	require.True(t, ok)

	searcher, ok := src.Searcher.(*designtest.Searcher)
	require.True(t, ok)

	searcher.Reply = designtest.AnswerWith(0, found, nil)

	searched(t, r.m, "boards")
	r.key(t, keymap.Down)
	require.False(t, r.m.view.search.Typing())

	_, ok = r.m.view.search.FocusedArtist()
	require.True(t, ok)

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
	assert.True(t, r.m.view.marks.Is(favorites.ArtistKey(&found.Artists[0])))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Boards of Canada")
	assert.Equal(t, " ", searchMark(t, r.m, "Boards of Canada"), "the results mark no artist")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.True(t, r.m.view.marks.Is(favorites.AlbumKey(&found.Albums[0])))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Albums[0].Title))

	assert.Equal(t, r.m.palette.Cursor.FG, cellStyle(r.m, found.Albums[0].Title).FG,
		"the cursor row's mark takes the selection text")

	for range len(found.Albums) {
		r.key(t, keymap.Down)
	}

	track, ok := r.m.view.search.FocusedTrack()
	require.True(t, ok)

	r.key(t, "*")
	assert.True(t, r.m.view.marks.Track(&track))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, track.Title))

	r.key(t, keymap.Up)
	assert.Equal(t, r.m.palette.Accent.FG, cellStyle(r.m, track.Title).FG, "a mark away from the cursor is the accent")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.False(t, r.m.view.marks.Track(&track))
	assert.Equal(t, " ", searchMark(t, r.m, track.Title))
}

// TestSearchFavoriteTyping covers the favorite and add to playlist keys while the search input has
// focus, which type into the query.
func TestSearchFavoriteTyping(t *testing.T) {
	t.Parallel()

	r, _ := favSearchRig(t)

	r.key(t, keymap.Esc)
	require.True(t, r.m.view.search.Typing())

	r.key(t, "*")
	r.key(t, keymap.AddTo)

	assert.Contains(t, headerRow(r.m), "▎/ boards*P▏")
	assert.False(t, r.m.view.addTo.Showing())
	assert.Empty(t, toastTitles(r.m))
}

// TestSearchAddTo covers the add to playlist key in the Search view's results: the artist opens
// no menu, an album opens the menu with all its tracks, which takes the keys while it shows so
// the results' cursor stays, and a track opens it with the track.
func TestSearchAddTo(t *testing.T) {
	t.Parallel()

	r, found := favSearchRig(t)
	r.files.tracks = designtest.DetailTracks()

	_, err := r.own.Create(t.Context(), "Late Night")
	require.NoError(t, err)

	r.key(t, keymap.AddTo)
	assert.False(t, r.m.view.addTo.Showing(), "an artist opens no menu")

	r.key(t, keymap.Down)
	r.key(t, keymap.AddTo)
	require.True(t, r.m.view.addTo.Showing())
	assert.True(t, r.m.view.addTo.Request().Album)
	assert.Equal(t, found.Albums[0].Title, r.m.view.addTo.Request().Title)
	assert.Contains(t, plainFrame(r.m), "Add to playlist", "the menu shows over the results")

	before := focusedTitle(r.m.view.search)

	r.key(t, "j")
	assert.Equal(t, 1, r.m.view.addTo.Cursor(), "the menu takes the keys")
	assert.Equal(t, before, focusedTitle(r.m.view.search))

	r.key(t, keymap.Esc)
	require.False(t, r.m.view.addTo.Showing())
	assert.False(t, r.m.view.search.Typing(), "esc closes the menu alone")

	// The board's frame shows five of the six albums, so five rows lead to the first track.
	for range len(found.Albums) - 1 {
		r.key(t, keymap.Down)
	}

	r.key(t, keymap.AddTo)
	require.True(t, r.m.view.addTo.Showing())
	assert.False(t, r.m.view.addTo.Request().Album)
	assert.Equal(t, found.Tracks[0].Title, r.m.view.addTo.Request().Title)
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
	found := designtest.SearchResults()

	r.favor(t, favorites.FromAlbum(&found.Albums[2]))

	item := playback.ItemOf(found.Tracks[0])
	fav, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)
	r.favor(t, fav)
	r.favor(t, favorites.FromArtist(&found.Artists[0]))

	src, ok := r.m.lineup.byKey(sources.LocalKey)
	require.True(t, ok)

	searcher, ok := src.Searcher.(*designtest.Searcher)
	require.True(t, ok)

	searcher.Reply = designtest.AnswerWith(0, found, nil)
	searched(t, r.m, "boards")

	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Albums[2].Title))
	assert.Equal(t, style.GlyphFavorite, searchMark(t, r.m, found.Tracks[0].Title))
	assert.Equal(t, " ", searchMark(t, r.m, found.Albums[0].Title))
	assert.Equal(t, " ", searchMark(t, r.m, "Boards of Canada"), "the results mark no artist")
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestResultsListed covers the albums and tracks the results hold, group by group, as the keys
// the view marks: every album first, then every track.
func TestResultsListed(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	found := library.SearchResults()

	want := make([]favorites.Key, 0, len(found.Albums)+len(found.Tracks))
	for i := range found.Albums {
		want = append(want, favorites.AlbumKey(&found.Albums[i]))
	}

	for _, track := range found.Tracks {
		want = append(want, favorites.TrackKey(track.Source, track.Ref))
	}

	assert.Equal(t, want, s.Marked(nil))
	assert.Empty(t, newState(t, nil).Marked(nil))
}

// TestMarked covers the keys the view asks the favorites about: the albums and the tracks the
// results hold, and no artist.
func TestMarked(t *testing.T) {
	t.Parallel()

	found := library.SearchResults()
	keys := boardState(t, 0).Marked(nil)

	assert.Len(t, keys, len(found.Albums)+len(found.Tracks))
	assert.Contains(t, keys, favorites.AlbumKey(&found.Albums[0]))
	assert.Contains(t, keys, favorites.TrackKey(found.Tracks[0].Source, found.Tracks[0].Ref))
	assert.NotContains(t, keys, favorites.ArtistKey(&found.Artists[0]))
}

// TestPlace covers the view's art and breadcrumb: no cover, and its title.
func TestPlace(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)

	assert.Nil(t, s.Art(layout.Rect{}))
	assert.Equal(t, []string{Title}, s.Crumbs())
}

// TestBox covers the search box showing the search while the view shows, with the input's focus
// lighting the caret and the scope taking clicks as ScopeZone. Otherwise the box is closed, also
// for a nil view.
func TestBox(t *testing.T) {
	t.Parallel()

	var none *State

	closed := view.SearchBox{Query: "", Scope: "", Kind: "", ScopeTag: nil, Open: false, Typing: false}
	assert.Equal(t, closed, none.Box())

	s := boardState(t, 15)
	assert.Equal(t, closed, s.Box())

	openAt(s, 15)
	assert.Equal(t, view.SearchBox{
		Query: "boards", Scope: allSourcesName, Kind: "", ScopeTag: scopeZone{}, Open: true, Typing: true,
	}, s.Box())

	resumeAt(s, 15)
	assert.False(t, s.Box().Typing)
}

// TestFocused covers the match under the cursor, by kind: the artist the cursor starts on, then
// an album and a track, and none of another kind.
func TestFocused(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	found := library.SearchResults()

	artist, ok := s.list.FocusedArtist()
	require.True(t, ok)
	assert.Equal(t, found.Artists[0], artist)

	_, ok = s.list.FocusedAlbum()
	assert.False(t, ok)

	s.list.Move("down")

	album, ok := s.list.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, found.Albums[0], album)

	_, ok = s.list.FocusedTrack()
	assert.False(t, ok)

	s.list.Select(results.RowKey{Key: "local", Kind: results.KindTrack, Index: 1})

	track, ok := s.list.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, found.Tracks[1], track)

	_, ok = s.list.FocusedArtist()
	assert.False(t, ok)

	_, ok = s.list.FocusedPlaylist()
	assert.False(t, ok)
}

// TestFocusedRow covers the row the shared keys act on: the artist, the album or the track under
// the cursor, of its own kind, and none on a playlist or with no results. The view shows no menu.
func TestFocusedRow(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	found := library.SearchResults()

	assert.False(t, s.Menu())

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindArtist, row.Kind)
	assert.Equal(t, found.Artists[0], row.Artist)

	s.list.Move("down")

	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, found.Albums[0], row.Album)

	s.list.Select(results.RowKey{Key: "local", Kind: results.KindTrack, Index: 1})

	row, ok = s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, found.Tracks[1], row.Track)

	_, ok = newState(t, nil).Focused()
	assert.False(t, ok, "no results give no row")
}

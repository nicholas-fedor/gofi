// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// countedBrowser is a browser whose albums, artists and tracks report their sizes, as the local
// files' index does, with blank rows as many as a page holds, or fail.
type countedBrowser struct {
	// err fails the listing of failing when set.
	err error
	// failing is the kind of listing err fails.
	failing countKind
	// albums, artists and tracks are the sizes the listings report.
	albums, artists, tracks int
}

// errCount fails a count in the tests.
var errCount = errors.New("index locked")

// The counted browser lists albums, artists and tracks.
var (
	_ sources.Browser       = (*countedBrowser)(nil)
	_ sources.ArtistBrowser = (*countedBrowser)(nil)
	_ sources.TrackBrowser  = (*countedBrowser)(nil)
)

// Albums reports the album count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - sources.Page[sources.Album]: the page's blank albums, with the count as the total.
//   - error: err while the albums fail.
func (b *countedBrowser) Albums(_ context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	return sources.Page[sources.Album]{Items: blankRows[sources.Album](b.albums, q.Offset, q.Limit), Total: b.albums},
		b.fails(kindAlbums)
}

// AlbumTracks lists nothing.
//
// Returns:
//   - []sources.Track: nil.
//   - error: nil.
func (*countedBrowser) AlbumTracks(context.Context, string) ([]sources.Track, error) {
	return nil, nil
}

// Artists reports the artist count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the page's blank artists, with the count as the total.
//   - error: err while the artists fail.
func (b *countedBrowser) Artists(_ context.Context, q sources.ListQuery) (sources.Page[sources.Artist], error) {
	return sources.Page[sources.Artist]{Items: blankRows[sources.Artist](b.artists, q.Offset, q.Limit), Total: b.artists},
		b.fails(kindArtists)
}

// Tracks reports the track count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the page's blank tracks, with the count as the total.
//   - error: err while the tracks fail.
func (b *countedBrowser) Tracks(_ context.Context, q sources.ListQuery) (sources.Page[sources.Track], error) {
	return sources.Page[sources.Track]{Items: blankRows[sources.Track](b.tracks, q.Offset, q.Limit), Total: b.tracks},
		b.fails(kindTracks)
}

// fails returns err for the listing that fails.
//
// Parameters:
//   - kind: the listing asked for.
//
// Returns:
//   - error: err for the failing listing, or nil.
func (b *countedBrowser) fails(kind countKind) error {
	if kind == b.failing {
		return b.err
	}

	return nil
}

// blankRows returns the blank rows of one page of a listing of total rows.
//
// Parameters:
//   - total: how many rows the listing holds.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds.
//
// Returns:
//   - []T: the page's rows.
func blankRows[T any](total, offset, limit int) []T {
	return make([]T, min(max(total-offset, 0), limit))
}

// TestCountKind covers what the sidebar counts in each view: the kind each library view lists,
// albums in the views that list no one kind, and albums while a view shows in the open one's
// place.
func TestCountKind(t *testing.T) {
	t.Parallel()

	// tests lists a view with what it counts.
	tests := []struct {
		name     string
		open     tab
		covered  func(vw *view)
		expected countKind
	}{
		{name: "artists", open: tabArtists, expected: kindArtists},
		{name: "albums", open: tabAlbums, expected: kindAlbums},
		{name: "tracks", open: tabTracks, expected: kindTracks},
		{name: "playlists", open: tabPlaylists, expected: kindPlaylists},
		{name: "queue", open: tabQueue, expected: kindAlbums},
		{name: "radio", open: tabRadio, expected: kindAlbums},
		{name: "sources", open: tabSources, expected: kindAlbums},
		{name: "search", open: tabArtists, covered: func(vw *view) { vw.search = shownSearch(t) }, expected: kindAlbums},
		{name: "now playing", open: tabTracks, covered: func(vw *view) { vw.nowPlaying.Open = true }, expected: kindAlbums},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-120x36-playing")
			vw.tab = tt.open

			if tt.covered != nil {
				tt.covered(&vw)
			}

			assert.Equal(t, tt.expected, vw.countKind())
		})
	}
}

// TestSidebarCounts covers the sidebar's count of each source for each kind: a count a listing
// told, no count before one did, none for the local files' playlists, and none but its playlists
// for a source that keeps playlists alone, even when an album listing reported one.
func TestSidebarCounts(t *testing.T) {
	t.Parallel()

	list := lineup(t, 3)
	list[2].PlaylistsOnly = true

	set := newSourceSet(t.Context(), list)
	set.tallied("s0", kindAlbums, 1046)
	set.tallied("s0", kindArtists, 336)
	set.tallied("s0", kindTracks, 8412)
	set.tallied("s1", kindPlaylists, 11)
	set.tallied("s2", kindAlbums, 0)
	set.tallied("s2", kindPlaylists, 14)

	// shown describes the counts the sidebar shows, -1 where it shows none.
	shown := func(kind countKind) []int {
		entries := menuEntries(set, kind)
		counts := make([]int, 0, len(entries))

		for _, entry := range entries {
			if !entry.counted {
				entry.count = -1
			}

			counts = append(counts, entry.count)
		}

		return counts
	}

	assert.Equal(t, []int{1046, -1, -1}, shown(kindAlbums))
	assert.Equal(t, []int{336, -1, -1}, shown(kindArtists))
	assert.Equal(t, []int{8412, -1, -1}, shown(kindTracks))
	assert.Equal(t, []int{-1, 11, 14}, shown(kindPlaylists))

	count, counted := set.ownTotal(&list[2])
	assert.True(t, counted)
	assert.Equal(t, 14, count, "the YouTube card still counts its playlists")
}

// TestForgetEveryCount covers a removed source and one connected again losing the counts of
// every kind, not only its albums.
func TestForgetEveryCount(t *testing.T) {
	t.Parallel()

	list := lineup(t, 3)
	set := newSourceSet(t.Context(), list)
	kinds := []countKind{kindAlbums, kindArtists, kindTracks, kindPlaylists}

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			set.tallied(key, kind, 7)
		}
	}

	set.drop("s1")
	set.replace(list[2])

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			_, counted := set.tally(key, kind)
			assert.False(t, counted, "%s kind %d", key, kind)
		}
	}
}

// TestLocalCounts covers counting the local files: one row of each listing, each listing's size,
// a listing that reports no size left out, a browser that lists albums alone counting those, and
// a failure naming what it counted.
func TestLocalCounts(t *testing.T) {
	t.Parallel()

	counts, err := localCounts(t.Context(), &countedBrowser{err: nil, failing: 0, albums: 1046, artists: 336, tracks: 8412})
	require.NoError(t, err)
	assert.Equal(t, map[countKind]int{kindAlbums: 1046, kindArtists: 336, kindTracks: 8412}, counts)

	counts, err = localCounts(t.Context(), &countedBrowser{
		err: nil, failing: 0, albums: 12, artists: 3, tracks: sources.TotalUnknown,
	})
	require.NoError(t, err)
	assert.Equal(t, map[countKind]int{kindAlbums: 12, kindArtists: 3}, counts)

	counts, err = localCounts(t.Context(), listingBrowser(sources.LocalKey, 2, 2))
	require.NoError(t, err)
	assert.Equal(t, map[countKind]int{kindAlbums: 2}, counts)

	for kind, what := range map[countKind]string{kindAlbums: "albums", kindArtists: "artists", kindTracks: "tracks"} {
		_, err = localCounts(t.Context(), &countedBrowser{err: errCount, failing: kind, albums: 1, artists: 1, tracks: 1})
		require.ErrorIs(t, err, errCount)
		assert.ErrorContains(t, err, "count local "+what)
	}
}

// TestSidebarCountsFollowTheView covers the sidebar's counts following the open view through
// the model: the local files counted from their index at startup, then the artist, album, track
// and playlist counts as the views open, and album counts again in the Queue view.
func TestSidebarCountsFollowTheView(t *testing.T) {
	t.Parallel()

	files := &countedBrowser{err: nil, failing: 0, albums: 1046, artists: 336, tracks: 8412}
	m, _ := modelOver(t, files, listingBrowser("server:1", 10, 10))

	drain(t, m, m.Init())

	_, counted := m.lineup.tally(sources.LocalKey, kindTracks)
	require.True(t, counted, "the local files are counted before any view lists them")

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	// localCount returns the count the sidebar shows for the local files, or -1 for none.
	localCount := func() int {
		if !m.view.lineup[0].counted {
			return -1
		}

		return m.view.lineup[0].count
	}

	for _, step := range []struct {
		key      rune
		expected int
	}{
		{key: '1', expected: 336},
		{key: '2', expected: 1046},
		{key: '3', expected: 8412},
		{key: '4', expected: -1},
		{key: '5', expected: 1046},
	} {
		drain(t, m, send(m, keyRune(step.key)))
		assert.Equal(t, step.expected, localCount(), "after %c", step.key)
	}

	server, counted := m.lineup.tally("server:1", kindArtists)
	assert.False(t, counted, "no server is asked only to count, %d", server)
}

// TestArtistListingCounts covers the Artists view counting a source's artists once the listing
// told how many it holds: at once from a reported total, after the last page of a listing that
// reports none, and not before it.
func TestArtistListingCounts(t *testing.T) {
	t.Parallel()

	// tests lists a listing with the count it leaves after its first page, or -1 for none.
	tests := []struct {
		name           string
		artists, total int
		expected       int
	}{
		{
			name: "reported total", artists: designtest.ArtistsCount, total: designtest.ArtistsCount,
			expected: designtest.ArtistsCount,
		},
		{name: "short listing", artists: 30, total: sources.TotalUnknown, expected: 30},
		{name: "more to come", artists: designtest.ArtistsCount, total: sources.TotalUnknown, expected: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := designtest.ArtistsBoard()
			files.ArtistList, files.Total = files.ArtistList[:tt.artists], tt.total

			s, set, _ := newGlueArtists(t, artists.Rows(listRows(36)), files)
			first, ok := s.Update(openGlueArtists(s, set)())
			require.True(t, ok)

			settleGlueArtists(t, s, first)

			_, albums := set.total(sources.LocalKey)
			assert.False(t, albums, "the source counts albums, not artists")

			count, counted := set.tally(sources.LocalKey, kindArtists)
			if !counted {
				count = -1
			}

			assert.Equal(t, tt.expected, count)
		})
	}
}

// TestTrackListingCounts covers the Tracks view counting a source's tracks once the listing
// reached its end, here a listing that reports no total, as a Subsonic server's does, and never
// counting the favorites alone.
func TestTrackListingCounts(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, sources.LocalKey, 30, sources.TotalUnknown)
	liked := listingTracks(t, sources.LocalKey, 3, 3)
	state, lineup, _ := newGlueTracks(t, listRows(36), liked, trackSource(sources.LocalKey, localName, browser))

	landGlueTrackPages(t, state, state.Open(glueTracksSource(lineup)))

	count, counted := lineup.tally(sources.LocalKey, kindTracks)
	require.True(t, counted)
	assert.Equal(t, 30, count)

	lineup.forget(sources.LocalKey)

	landGlueTrackPages(t, state, state.ListFavorites(glueTracksSource(lineup)))
	require.True(t, state.FavoritesOnly())

	_, counted = lineup.tally(sources.LocalKey, kindTracks)
	assert.False(t, counted, "the favorites alone are no track count")
}

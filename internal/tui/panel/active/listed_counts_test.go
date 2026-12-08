// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// countedBrowser is a browser whose albums, artists and tracks report their sizes, as the local files' index does.
//
// Each page holds as many blank rows as fit. A page fails while err is set for its listing.
type countedBrowser struct {
	// err fails the listing of failing when set.
	err error
	// failing is the kind of listing err fails.
	failing sourcelist.CountKind
	// albums, artists and tracks are the sizes the listings report.
	albums, artists, tracks int
}

// The counted browser lists albums, artists and tracks.
var (
	_ source.Browser       = (*countedBrowser)(nil)
	_ source.ArtistBrowser = (*countedBrowser)(nil)
	_ source.TrackBrowser  = (*countedBrowser)(nil)
)

// Albums reports the album count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page's blank albums, with the count as the total.
//   - error: err while the albums fail.
func (b *countedBrowser) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: blankRows[catalog.Album](b.albums, q.Offset, q.Limit), Total: b.albums},
		b.fails(sourcelist.CountAlbums)
}

// AlbumTracks lists nothing.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: nil.
func (*countedBrowser) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// Artists reports the artist count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page's blank artists, with the count as the total.
//   - error: err while the artists fail.
func (b *countedBrowser) Artists(_ context.Context, q catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{Items: blankRows[catalog.Artist](b.artists, q.Offset, q.Limit), Total: b.artists},
		b.fails(sourcelist.CountArtists)
}

// Tracks reports the track count.
//
// Parameters:
//   - q: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page's blank tracks, with the count as the total.
//   - error: err while the tracks fail.
func (b *countedBrowser) Tracks(_ context.Context, q catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{Items: blankRows[catalog.Track](b.tracks, q.Offset, q.Limit), Total: b.tracks},
		b.fails(sourcelist.CountTracks)
}

// fails returns err for the listing that fails.
//
// Parameters:
//   - kind: the listing asked for.
//
// Returns:
//   - error: err for the failing listing, or nil.
func (b *countedBrowser) fails(kind sourcelist.CountKind) error {
	if kind == b.failing {
		return b.err
	}

	return nil
}

// TestSidebarCountsFollowTheView covers the sidebar's counts following the open view.
//
// The local files are counted from their index at startup. Then the artist, album, track and playlist counts show
// as the views open. Album counts show again in the Queue view.
//
// Each count shows as soon as its view opens, before the view's own listing arrives, since the
// startup count supplied it.
func TestSidebarCountsFollowTheView(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := &countedBrowser{err: nil, failing: 0, albums: 1046, artists: 336, tracks: 8412}
		server := rig.ListingBrowser("server:1", 10, 10)

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Start()
		r.Size(120, 36)

		for _, step := range []struct {
			key      string
			expected int
		}{
			{key: "1", expected: 336},
			{key: "2", expected: 1046},
			{key: "3", expected: 8412},
			{key: "4", expected: -1},
			{key: "5", expected: 1046},
		} {
			listing := r.Update(r.Key(step.key))
			assert.Equal(t, step.expected, sidebarCount(t, r, localName), "as %s opens", step.key)

			r.Run(listing)
			assert.Equal(t, step.expected, sidebarCount(t, r, localName), "after %s", step.key)
		}

		assert.Empty(t, server.Queries, "no server is asked only to count")
		assert.Equal(t, -1, sidebarCount(t, r, "server 1"))
	})
}

// TestArtistListingCounts covers the Artists view counting a source's artists once the listing told how many.
//
// It counts at once from a reported total. A listing that reports none counts after its last page, but not
// before it.
func TestArtistListingCounts(t *testing.T) {
	t.Parallel()

	// tests lists a listing with the count it leaves after its first page, or -1 for none.
	tests := []struct {
		name           string
		artists, total int
		expected       int
	}{
		{
			name: "reported total", artists: library.ArtistsCount, total: library.ArtistsCount,
			expected: library.ArtistsCount,
		},
		{name: "short listing", artists: 30, total: catalog.TotalUnknown, expected: 30},
		{name: "more to come", artists: library.ArtistsCount, total: catalog.TotalUnknown, expected: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := library.ArtistsBoard()
			files.ArtistList, files.Total = files.ArtistList[:tt.artists], tt.total

			s, set := newArtists(t, layout.PanelHeight(36), files)
			first, ok := s.Update(s.Open()())
			require.True(t, ok)

			settleArtists(t, s, first)

			_, albums := set.Total(source.LocalKey)
			assert.False(t, albums, "the source counts albums, not artists")

			count, counted := listedCount(t, set, source.LocalKey, sourcelist.CountArtists)
			if !counted {
				count = -1
			}

			assert.Equal(t, tt.expected, count)
		})
	}
}

// TestTrackListingCounts covers the Tracks view counting a source's tracks once the listing reached its end.
//
// Here the listing reports no total, as a Subsonic server's does. The view never counts the favorites alone.
func TestTrackListingCounts(t *testing.T) {
	t.Parallel()

	browser := listingTracks(t, source.LocalKey, 30, catalog.TotalUnknown)
	liked := listingTracks(t, source.LocalKey, 3, 3)

	files := rig.Over(browser)[0]
	files.Status = source.StatusConnected

	state, set := newTracks(t, layout.PanelHeight(36), liked, files)

	landTracks(t, state, state.Open())

	count, counted := listedCount(t, set, source.LocalKey, sourcelist.CountTracks)
	require.True(t, counted)
	assert.Equal(t, 30, count)

	require.True(t, set.Replace(&files), "the local files connect again, which forgets their counts")

	for _, key := range []string{keymap.SortMenu, keymap.Down} {
		cmd, ok := state.Key(key, "")
		require.True(t, ok)
		require.Nil(t, cmd)
	}

	chosen, _ := state.Key(keymap.Enter, "")
	require.NotNil(t, chosen, "Favorites only lists the tracks again")
	landTracks(t, state, chosen)

	_, counted = listedCount(t, set, source.LocalKey, sourcelist.CountTracks)
	assert.False(t, counted, "the favorites alone are no track count")
}

// blankRows returns the blank rows of one page of a listing of total rows.
//
// Parameters:
//   - total: how many rows the listing holds.
//   - offset: how many rows come before the page.
//   - limit: the most rows in the page.
//
// Returns:
//   - []T: the page's rows.
func blankRows[T any](total, offset, limit int) []T {
	return make([]T, min(max(total-offset, 0), limit))
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//   - n: how many tracks it lists.
//   - total: the total it reports, or [catalog.TotalUnknown].
//
// Returns:
//   - *library.TracksBrowser: the browser.
func listingTracks(t *testing.T, key string, n, total int) *library.TracksBrowser {
	t.Helper()

	return &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.TrackListing(key, n), Queries: nil,
		Total: total,
	}
}

// listedCount returns the count the sidebar lists for the source with key while the open view
// counts kind.
//
// Parameters:
//   - t: the test, failed when the sidebar does not list the source.
//   - follower: the sources.
//   - key: the source's key.
//   - kind: what the open view counts.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether the sidebar shows a count.
func listedCount(t *testing.T, follower *sourcelist.Follower, key string, kind sourcelist.CountKind) (int, bool) {
	t.Helper()

	for _, choice := range follower.SidebarChoices(kind) {
		if choice.Key == key {
			return choice.Count, choice.Counted
		}
	}

	require.Failf(t, "no source in the sidebar", "key %s", key)

	return 0, false
}

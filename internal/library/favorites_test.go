// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// favoritesFake lists its favorites, which are stored newest first, or fails with its error.
type favoritesFake struct {
	// err fails every call when set.
	err error
	// held are the favorites.
	held []favorites.Favorite
}

// tracksFake is a source's browser that lists no albums and gives every album the same tracks, or
// fails when err is set.
type tracksFake struct {
	// err fails every call when set.
	err error
	// tracks are the tracks of every album.
	tracks []catalog.Track
}

// overlapFake is a source's browser whose AlbumTracks calls each wait until a set number of them
// run at once. A call waits up to a second and fails when they do not.
type overlapFake struct {
	tracksFake

	// all closes once want calls run.
	all chan struct{}
	// calls counts the calls.
	calls atomic.Int64
	// want is how many calls must run at once.
	want int64
}

// stationFavoritesFake marks the stations whose IDs it holds, or fails with err.
type stationFavoritesFake struct {
	// err fails every call when set.
	err error
	// held are the IDs of the favorite stations.
	held map[int64]bool
	// asked are the IDs of the last call.
	asked []int64
}

// The failures of the fakes.
var (
	// errNoOverlap is the failure of a call to the fake that waits for its calls to run at once,
	// when the call ran alone.
	errNoOverlap = errors.New("the lookups did not run at once")
	// errOffline is the failure of a fake that is down.
	errOffline = errors.New("offline")
)

// The fakes serve the favorite albums' tests.
var (
	_ FavoriteLister = (*favoritesFake)(nil)
	_ source.Browser = (*tracksFake)(nil)
	_ source.Browser = (*overlapFake)(nil)
)

// errStations is the failure of a fake that is down.
var errStations = errors.New("stations unreadable")

// The fake marks the favorite stations.
var _ StationFavorites = (*stationFavoritesFake)(nil)

// From returns the page of the held favorites of a kind from the source with key.
//
// Parameters:
//   - _: unused.
//   - kind: the kind.
//   - key: the source's key.
//   - query: the page.
//
// Returns:
//   - catalog.Page[favorites.Favorite]: the page, with every match counted as its total.
//   - error: f.err.
func (f *favoritesFake) From(
	_ context.Context, kind favorites.Kind, key string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	if f.err != nil {
		return catalog.Page[favorites.Favorite]{}, f.err
	}

	var found []favorites.Favorite

	for _, fav := range f.held {
		if fav.Kind == kind && fav.Source == key {
			found = append(found, fav)
		}
	}

	page := found[min(query.Offset, len(found)):]
	if query.Limit > 0 {
		page = page[:min(query.Limit, len(page))]
	}

	return catalog.Page[favorites.Favorite]{Items: page, Total: len(found)}, nil
}

// AlbumTracks waits until want calls run, then returns the tracks.
//
// Parameters:
//   - ctx: bounds the wait.
//   - _: unused.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the failure of a call that ran alone for a second, or the cause of ctx.
func (f *overlapFake) AlbumTracks(ctx context.Context, _ string) ([]catalog.Track, error) {
	if f.calls.Add(1) == f.want {
		close(f.all)
	}

	select {
	case <-f.all:
		return f.tracks, nil
	case <-time.After(time.Second):
		return nil, errNoOverlap
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// AlbumTracks returns the tracks, or the failure.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: f.err.
func (f *tracksFake) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return f.tracks, f.err
}

// Albums lists nothing.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: always nil.
func (*tracksFake) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
}

// favoriteAlbum returns the favorite of an album of the local files, an hour long.
//
// Parameters:
//   - title: the album's title, which is also its ref.
//
// Returns:
//   - favorites.Favorite: the favorite.
func favoriteAlbum(title string) favorites.Favorite {
	return favorites.FromAlbum(&catalog.Album{
		Source: source.LocalKey, Ref: title, Title: title, Artist: "", Genre: "", Year: 0,
		Added: time.Time{}, Tracks: 0, Duration: time.Hour,
	})
}

// TestFavoriteBrowser covers the listing of a source's favorite albums:
//   - the source's alone, page by page, in the order asked either way.
//   - each with its tracks' count and length as its source gives them, or what its favorite
//     knows when they do not load.
//   - an album's tracks as the source lists them.
//   - favorites that cannot be listed.
func TestFavoriteBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	other := favorites.FromAlbum(&catalog.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	lister := &favoritesFake{err: nil, held: []favorites.Favorite{
		favoriteAlbum("Blue Lines"), other, favoriteAlbum("Protection"), favoriteAlbum("Mezzanine"),
	}}
	files := &tracksFake{err: nil, tracks: []catalog.Track{
		{Title: "Angel", Duration: 6 * time.Minute}, {Title: "Teardrop", Duration: 5 * time.Minute},
	}}

	listing := FavoriteAlbums{Lister: lister, Browser: files, Articles: catalog.DefaultArticles, Key: source.LocalKey}

	page, err := listing.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 1, Limit: 1, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "another source's favorite is left out")
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Mezzanine", page.Items[0].Title)

	reversed, err := listing.Albums(ctx, catalog.AlbumQuery{
		Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortName, Reversed: true,
	})
	require.NoError(t, err)
	require.Len(t, reversed.Items, 1)
	assert.Equal(t, "Protection", reversed.Items[0].Title, "Z to A")
	assert.Equal(t, 2, page.Items[0].Tracks)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "the longer of the two lengths stays")

	tracks, err := listing.AlbumTracks(ctx, "Mezzanine")
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	files.err = errOffline

	page, err = listing.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "an album whose tracks do not load keeps its own")
	assert.Zero(t, page.Items[0].Tracks)

	_, err = listing.AlbumTracks(ctx, "Mezzanine")
	require.ErrorIs(t, err, errOffline)

	lister.err = errOffline

	_, err = listing.Albums(ctx, catalog.AlbumQuery{})
	require.ErrorIs(t, err, errOffline)
}

// TestFavoriteBrowserLookups covers looking up a page's albums at once rather than one after
// another.
func TestFavoriteBrowserLookups(t *testing.T) {
	t.Parallel()

	lister := &favoritesFake{err: nil, held: []favorites.Favorite{
		favoriteAlbum("Heligoland"), favoriteAlbum("Blue Lines"), favoriteAlbum("Protection"),
	}}
	files := &overlapFake{
		err: nil, tracks: []catalog.Track{{Title: "Angel", Duration: 6 * time.Minute}},
		all: make(chan struct{}), calls: atomic.Int64{}, want: 3,
	}

	page, err := FavoriteAlbums{
		Lister: lister, Browser: files, Articles: catalog.DefaultArticles, Key: source.LocalKey,
	}.Albums(t.Context(),
		catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 3})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)

	for _, album := range page.Items {
		assert.Equal(t, 1, album.Tracks, "%s is looked up beside the others", album.Title)
	}
}

// FavoriteStations reports which of the stations with ids the fake holds.
//
// Parameters:
//   - _: unused.
//   - ids: the stations' IDs.
//
// Returns:
//   - map[int64]bool: true for each held ID.
//   - error: f.err.
func (f *stationFavoritesFake) FavoriteStations(_ context.Context, ids []int64) (map[int64]bool, error) {
	f.asked = ids

	if f.err != nil {
		return nil, f.err
	}

	marked := map[int64]bool{}

	for _, id := range ids {
		if f.held[id] {
			marked[id] = true
		}
	}

	return marked, nil
}

// TestFavoriteStations covers which stations are favorites: every listed station is asked about
// at once, none is asked without favorites or stations, and a failure is wrapped.
func TestFavoriteStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	listed := []stations.Station{{ID: 3, Name: "FIP"}, {ID: 7, Name: "KEXP 90.3"}}
	favs := &stationFavoritesFake{err: nil, held: map[int64]bool{7: true}, asked: nil}

	marked, err := FavoriteStations(ctx, favs, listed)
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{7: true}, marked)
	assert.Equal(t, []int64{3, 7}, favs.asked)

	marked, err = FavoriteStations(ctx, nil, listed)
	require.NoError(t, err)
	assert.Empty(t, marked, "no favorites mark none")

	favs.asked = nil

	marked, err = FavoriteStations(ctx, favs, nil)
	require.NoError(t, err)
	assert.Empty(t, marked)
	assert.Nil(t, favs.asked, "no stations ask nothing")

	favs.err = errStations

	_, err = FavoriteStations(ctx, favs, listed)
	require.ErrorIs(t, err, errStations)
	require.ErrorContains(t, err, "find favorite stations")
}

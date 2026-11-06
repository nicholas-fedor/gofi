// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// favoritesFake lists the favorites it holds, newest first as they are held, or fails with err.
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
	tracks []media.Track
}

// overlapFake is a source's browser whose AlbumTracks calls each wait until want of them run at
// once. A call waits up to a second and fails when they do not.
type overlapFake struct {
	tracksFake

	// all closes once want calls run.
	all chan struct{}
	// calls counts the calls.
	calls atomic.Int64
	// want is how many calls must run at once.
	want int64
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
	_ view.FavoriteLister = (*favoritesFake)(nil)
	_ source.Browser      = (*tracksFake)(nil)
	_ source.Browser      = (*overlapFake)(nil)
)

// From returns the page of the held favorites of a kind from the source with key.
//
// Parameters:
//   - _: unused.
//   - kind: the kind.
//   - key: the source's key.
//   - query: the page.
//
// Returns:
//   - media.Page[favorites.Favorite]: the page, with every match counted as its total.
//   - error: f.err.
func (f *favoritesFake) From(
	_ context.Context, kind favorites.Kind, key string, query media.ListQuery,
) (media.Page[favorites.Favorite], error) {
	if f.err != nil {
		return media.Page[favorites.Favorite]{}, f.err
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

	return media.Page[favorites.Favorite]{Items: page, Total: len(found)}, nil
}

// AlbumTracks returns the tracks, or the failure.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: f.err.
func (f *tracksFake) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return f.tracks, f.err
}

// Albums lists nothing.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - media.Page[media.Album]: an empty page.
//   - error: always nil.
func (*tracksFake) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{Items: nil, Total: 0}, nil
}

// AlbumTracks waits until want calls run, then returns the tracks.
//
// Parameters:
//   - ctx: bounds the wait.
//   - _: unused.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: the failure of a call that ran alone for a second, or the cause of ctx.
func (f *overlapFake) AlbumTracks(ctx context.Context, _ string) ([]media.Track, error) {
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

// favoriteAlbum returns the favorite of an album of the local files, an hour long.
//
// Parameters:
//   - title: the album's title, which is also its ref.
//
// Returns:
//   - favorites.Favorite: the favorite.
func favoriteAlbum(title string) favorites.Favorite {
	return favorites.FromAlbum(&media.Album{
		Source: source.LocalKey, Ref: title, Title: title, Artist: "", Genre: "", Year: 0,
		Added: time.Time{}, Tracks: 0, Duration: time.Hour,
	})
}

// TestFavoriteBrowser covers the listing of a source's favorite albums:
//   - the source's alone, page by page.
//   - each with its tracks' count and length as its source gives them, or what its favorite
//     knows when they do not load.
//   - an album's tracks as the source lists them.
//   - favorites that cannot be listed.
func TestFavoriteBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	other := favorites.FromAlbum(&media.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	lister := &favoritesFake{err: nil, held: []favorites.Favorite{
		favoriteAlbum("Blue Lines"), other, favoriteAlbum("Protection"), favoriteAlbum("Mezzanine"),
	}}
	files := &tracksFake{err: nil, tracks: []media.Track{
		{Title: "Angel", Duration: 6 * time.Minute}, {Title: "Teardrop", Duration: 5 * time.Minute},
	}}

	listing := favoriteAlbums{lister: lister, browser: files, key: source.LocalKey}

	page, err := listing.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "another source's favorite is left out")
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Protection", page.Items[0].Title)
	assert.Equal(t, 2, page.Items[0].Tracks)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "the longer of the two lengths stays")

	tracks, err := listing.AlbumTracks(ctx, "Mezzanine")
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	files.err = errOffline

	page, err = listing.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "an album whose tracks do not load keeps its own")
	assert.Zero(t, page.Items[0].Tracks)

	_, err = listing.AlbumTracks(ctx, "Mezzanine")
	require.ErrorIs(t, err, errOffline)

	lister.err = errOffline

	_, err = listing.Albums(ctx, media.AlbumQuery{})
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
		err: nil, tracks: []media.Track{{Title: "Angel", Duration: 6 * time.Minute}},
		all: make(chan struct{}), calls: atomic.Int64{}, want: 3,
	}

	page, err := favoriteAlbums{lister: lister, browser: files, key: source.LocalKey}.Albums(t.Context(),
		media.AlbumQuery{Artist: "", Offset: 0, Limit: 3})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)

	for _, album := range page.Items {
		assert.Equal(t, 1, album.Tracks, "%s is looked up beside the others", album.Title)
	}
}

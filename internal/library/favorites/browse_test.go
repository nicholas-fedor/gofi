// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// albumsFake is a source's browser that lists no albums and gives every album the same tracks, or
// fails when err is set.
type albumsFake struct {
	// err fails every call when set.
	err error
	// tracks are the tracks of every album.
	tracks []media.Track
}

// overlapFake is a source's browser whose AlbumTracks calls each wait, for up to a second, until
// want of them run at once, and fail when they do not.
type overlapFake struct {
	albumsFake

	// all closes once want calls run.
	all chan struct{}
	// calls counts the calls.
	calls atomic.Int64
	// want is how many calls must run at once.
	want int64
}

// countingChecker marks every favorite available and counts the favorites it was asked about.
type countingChecker struct {
	// checked counts the favorites.
	checked atomic.Int64
}

// errNoOverlap is the failure of an [overlapFake] call that ran alone.
var errNoOverlap = errors.New("the lookups did not run at once")

// The fakes serve the album browser's tests.
var (
	_ source.Browser = (*albumsFake)(nil)
	_ source.Browser = (*overlapFake)(nil)
)

// AlbumTracks returns the tracks, or the failure.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []media.Track: the tracks.
//   - error: f.err.
func (f *albumsFake) AlbumTracks(context.Context, string) ([]media.Track, error) {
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
func (*albumsFake) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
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
//   - error: [errNoOverlap] after a second alone, or the cause of ctx.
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

// Check marks every favorite available, counting them.
//
// Parameters:
//   - _: unused.
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: always nil.
func (c *countingChecker) Check(_ context.Context, favs []Favorite) ([]availability.Availability, error) {
	c.checked.Add(int64(len(favs)))

	return make([]availability.Availability, len(favs)), nil
}

// TestAlbumBrowser covers the listing of a source's favorite albums: the source's alone, newest
// first, page by page, each with its tracks' count and length as its source gives them, or what
// its favorite knows when they do not load, and a library that cannot list.
func TestAlbumBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	files := &albumsFake{err: nil, tracks: []media.Track{
		{Title: "Angel", Duration: 6 * time.Minute}, {Title: "Teardrop", Duration: 5 * time.Minute},
	}}

	for _, title := range []string{"Mezzanine", "Protection", "Blue Lines"} {
		fav := FromAlbum(&media.Album{Source: source.LocalKey, Ref: title, Title: title, Duration: time.Hour})

		_, err := lib.Add(ctx, &fav)
		require.NoError(t, err)
	}

	other := FromAlbum(&media.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	_, err := lib.Add(ctx, &other)
	require.NoError(t, err)

	listing := NewAlbumBrowser(lib, files, source.LocalKey)

	page, err := listing.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "another source's favorite is left out")
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Protection", page.Items[0].Title, "newest first")
	assert.Equal(t, 2, page.Items[0].Tracks)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "the longer of the two lengths stays")

	tracks, err := listing.AlbumTracks(ctx, "Mezzanine")
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	files.err = errors.New("offline")

	page, err = listing.Albums(ctx, media.AlbumQuery{Artist: "", Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "an album whose tracks do not load keeps its own")
	assert.Zero(t, page.Items[0].Tracks)

	_, err = listing.AlbumTracks(ctx, "Mezzanine")
	require.Error(t, err)

	require.NoError(t, lib.db.Close())

	_, err = listing.Albums(ctx, media.AlbumQuery{})
	require.Error(t, err)
}

// TestAlbumBrowserPage covers what a page of a source's favorite albums costs: only the page's
// favorites are read and checked, not every favorite album, and the page's albums are looked up
// at once rather than one after another.
func TestAlbumBrowserPage(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	checker := &countingChecker{}
	lib.UseChecker(checker)

	for _, title := range []string{"Mezzanine", "Protection", "Blue Lines", "Heligoland"} {
		fav := FromAlbum(&media.Album{Source: source.LocalKey, Ref: title, Title: title})

		_, err := lib.Add(ctx, &fav)
		require.NoError(t, err)
	}

	other := FromAlbum(&media.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	_, err := lib.Add(ctx, &other)
	require.NoError(t, err)

	files := &overlapFake{
		err: nil, tracks: []media.Track{{Title: "Angel", Duration: 6 * time.Minute}},
		all: make(chan struct{}), calls: atomic.Int64{}, want: 3,
	}

	page, err := NewAlbumBrowser(lib, files, source.LocalKey).Albums(ctx,
		media.AlbumQuery{Artist: "", Offset: 1, Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total)
	require.Len(t, page.Items, 3)
	assert.Equal(t, int64(3), checker.checked.Load(), "only the page's favorites are checked")

	for _, album := range page.Items {
		assert.Equal(t, 1, album.Tracks, "%s is looked up beside the others", album.Title)
	}
}

// TestTrackBrowser covers the listing of a source's favorite tracks, newest first, page by page,
// without another source's, and a library that cannot list.
func TestTrackBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	added(t, lib, song("Angel"), KindTrack)
	added(t, lib, song("Teardrop"), KindTrack)
	added(t, lib, song("Angel"), KindAlbum)

	listing := NewTrackBrowser(lib, source.LocalKey)

	page, err := listing.Tracks(ctx, media.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Teardrop", page.Items[0].Title)

	page, err = NewTrackBrowser(lib, "subsonic:3").Tracks(ctx, media.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	require.NoError(t, lib.db.Close())

	_, err = listing.Tracks(ctx, media.ListQuery{})
	require.Error(t, err)
}

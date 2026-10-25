// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// albumsFake is a source's browser that lists no albums and gives every album the same tracks, or
// fails when err is set.
type albumsFake struct {
	// err fails every call when set.
	err error
	// tracks are the tracks of every album.
	tracks []media.Track
}

// albumsFake serves the album browser's tests.
var _ sources.Browser = (*albumsFake)(nil)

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
		fav := FromAlbum(&media.Album{Source: sources.LocalKey, Ref: title, Title: title, Duration: time.Hour})

		_, err := lib.Add(ctx, &fav)
		require.NoError(t, err)
	}

	other := FromAlbum(&media.Album{Source: "navidrome:3", Ref: "al-9", Title: "Elsewhere"})
	_, err := lib.Add(ctx, &other)
	require.NoError(t, err)

	listing := NewAlbumBrowser(lib, files, sources.LocalKey)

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

// TestTrackBrowser covers the listing of a source's favorite tracks, newest first, page by page,
// without another source's, and a library that cannot list.
func TestTrackBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	added(t, lib, song("Angel"), KindTrack)
	added(t, lib, song("Teardrop"), KindTrack)
	added(t, lib, song("Angel"), KindAlbum)

	listing := NewTrackBrowser(lib, sources.LocalKey)

	page, err := listing.Tracks(ctx, media.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Teardrop", page.Items[0].Title)

	page, err = NewTrackBrowser(lib, "navidrome:3").Tracks(ctx, media.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	require.NoError(t, lib.db.Close())

	_, err = listing.Tracks(ctx, media.ListQuery{})
	require.Error(t, err)
}

// TestPageOf covers one page of a listing held whole: from its offset up to its limit, every row
// from the offset with no limit, and none past the end.
func TestPageOf(t *testing.T) {
	t.Parallel()

	all := []int{1, 2, 3, 4}

	assert.Equal(t, []int{2, 3}, pageOf(all, 1, 2))
	assert.Equal(t, []int{3, 4}, pageOf(all, 2, 0))
	assert.Empty(t, pageOf(all, 9, 2))
	assert.Equal(t, []int{1}, pageOf(all, -1, 1))
}

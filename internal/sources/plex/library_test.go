// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestAlbums covers paging through a music library's albums, newest first: a full page, a short
// last page, a page past the end and an empty library, each with the library's total.
func TestAlbums(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{3, 0}))

	// tests lists each page asked for and the library it is asked of.
	tests := []struct {
		// name names the case.
		name string
		// section is the key of the music library.
		section string
		// want are the rating keys of the albums on the page.
		want []string
		// start is how many albums come before the page.
		start int
		// size is the most albums the page holds.
		size int
		// total is how many albums the library holds.
		total int
	}{
		{name: "first page", section: "3", want: []string{"320", "321"}, start: 0, size: 2, total: 3},
		{name: "short last page", section: "3", want: []string{"322"}, start: 2, size: 2, total: 3},
		{name: "past the end", section: "3", want: []string{}, start: 5, size: 2, total: 3},
		{name: "empty library", section: "4", want: []string{}, start: 0, size: 100, total: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			albums, total, err := server.Albums(t.Context(), tt.section, tt.start, tt.size)
			require.NoError(t, err)
			assert.Equal(t, tt.want, keysOf(albums))
			assert.Equal(t, tt.total, total)
		})
	}
}

// TestAlbumFields covers what a listed album carries: its type, title, artist, year, track
// count, length and when it was added.
func TestAlbumFields(t *testing.T) {
	t.Parallel()

	albums, _, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Albums(t.Context(), "3", 0, 1)
	require.NoError(t, err)
	require.Len(t, albums, 1)

	album := albums[0]
	assert.Equal(t, ItemAlbum, album.Type)
	assert.Equal(t, "Album 3-0", album.Title)
	assert.Equal(t, "Artist 3-0", album.Artist())
	assert.Equal(t, 1998, album.ReleaseYear())
	assert.Equal(t, 2, album.LeafCount)
	assert.Equal(t, 2*time.Minute, album.Length())
	assert.Equal(t, time.Unix(1700000000, 0), album.Added())
}

// TestAlbumsIgnoredPaging covers a server that ignores the paging and sends more albums than
// asked for: only as many as asked for are returned.
func TestAlbumsIgnoredPaging(t *testing.T) {
	t.Parallel()

	server := cannedServer(t, http.StatusOK, `{"MediaContainer":{"totalSize":3,"Metadata":[
		{"ratingKey":"1","type":"album"},{"ratingKey":"2","type":"album"},{"ratingKey":"3","type":"album"}]}}`)

	albums, total, err := server.Albums(t.Context(), "3", 0, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"1", "2"}, keysOf(albums))
	assert.Equal(t, 3, total)
}

// TestChildren covers an artist's albums, an album's tracks and a track, which has none, each
// child with its type and parent.
func TestChildren(t *testing.T) {
	t.Parallel()

	server := newFakeServer(t, plextest.New(t, 0, [2]int{2, 0}))

	// tests lists each item whose children are asked for.
	tests := []struct {
		// name names the case.
		name string
		// key is the rating key of the item.
		key string
		// kind is the type every child should have.
		kind string
		// parent is the parent title every child should carry.
		parent string
		// want are the rating keys of the children.
		want []string
	}{
		{name: "artist", key: "310", kind: ItemAlbum, parent: "Artist 3-0", want: []string{"320", "321"}},
		{name: "album", key: "321", kind: ItemTrack, parent: "Album 3-1", want: []string{"332", "333"}},
		{name: "track", key: "330", kind: "", parent: "", want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			children, err := server.Children(t.Context(), tt.key)
			require.NoError(t, err)
			assert.Equal(t, tt.want, keysOf(children))

			for _, child := range children {
				assert.Equal(t, tt.kind, child.Type)
				assert.Equal(t, tt.parent, child.ParentTitle)
			}
		})
	}
}

// TestAlbumTracks covers an album's tracks in order with their files, and the album, artist and
// year the server hoisted onto the listing filled back in.
func TestAlbumTracks(t *testing.T) {
	t.Parallel()

	tracks, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Children(t.Context(), "320")
	require.NoError(t, err)
	require.Len(t, tracks, 2)

	for i, track := range tracks {
		assert.Equal(t, "Track 3-0-"+strconv.Itoa(i+1), track.Title)
		assert.Equal(t, i+1, track.Index)
		assert.Equal(t, 1, track.ParentIndex)
		assert.Equal(t, "Album 3-0", track.ParentTitle)
		assert.Equal(t, "Artist 3-0", track.Artist())
		assert.Equal(t, 1998, track.ReleaseYear())
		assert.Equal(t, time.Minute, track.Length())

		part, ok := track.File()
		require.True(t, ok)
		assert.Equal(t, "/library/parts/33"+strconv.Itoa(i)+"/1/file.flac", part.Key)
	}
}

// TestChildrenNotFound covers an item the server does not have.
func TestChildrenNotFound(t *testing.T) {
	t.Parallel()

	_, err := newFakeServer(t, plextest.New(t, 0, [2]int{1, 0})).Children(t.Context(), "399")
	require.ErrorIs(t, err, ErrNotFound)
}

// TestKeyRefusals covers keys that are not all digits being refused before any request. A key
// from the saved queue could otherwise reach another path on the server.
func TestKeyRefusals(t *testing.T) {
	t.Parallel()

	server := refusingServer(t)

	for _, key := range []string{"", "3a", "../3", "3/children", "-3", " 3", "３", "3,4"} {
		t.Run(strconv.Quote(key), func(t *testing.T) {
			t.Parallel()

			_, _, err := server.Albums(t.Context(), key, 0, 1)
			require.ErrorIs(t, err, ErrBadKey)

			_, err = server.Children(t.Context(), key)
			require.ErrorIs(t, err, ErrBadKey)

			_, err = server.Metadata(t.Context(), []string{"330", key})
			require.ErrorIs(t, err, ErrBadKey)
		})
	}
}

// TestAlbumsPageRefusals covers pages that start before the first album or hold none being
// refused before any request. Some servers read a page of none as no limit, which is slow on a
// large library.
func TestAlbumsPageRefusals(t *testing.T) {
	t.Parallel()

	server := refusingServer(t)

	// tests lists each page the client refuses.
	tests := []struct {
		// name names the case.
		name string
		// start is how many albums come before the page.
		start int
		// size is the most albums the page holds.
		size int
	}{
		{name: "before the first", start: -1, size: 1},
		{name: "none", start: 0, size: 0},
		{name: "negative size", start: 0, size: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, _, err := server.Albums(t.Context(), "3", tt.start, tt.size)
			require.ErrorIs(t, err, ErrBadPage)
		})
	}
}

// TestExpiredToken covers every library call reporting a refused token as [ErrExpired], which
// tells the caller to renew it and try again.
func TestExpiredToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	server := newFakeServer(t, fake)

	fake.Expire()

	// tests lists each library call made with the expired token.
	tests := []struct {
		// call makes the library call and returns its error.
		call func(ctx context.Context) error
		// name names the case.
		name string
	}{
		{name: "albums", call: func(ctx context.Context) error {
			_, _, err := server.Albums(ctx, "3", 0, 1)

			return err
		}},
		{name: "children", call: func(ctx context.Context) error {
			_, err := server.Children(ctx, "310")

			return err
		}},
		{name: "metadata", call: func(ctx context.Context) error {
			_, err := server.Metadata(ctx, []string{"330"})

			return err
		}},
		{name: "search", call: func(ctx context.Context) error {
			_, err := server.Search(ctx, "album", 1)

			return err
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, tt.call(t.Context()), ErrExpired)
		})
	}
}

// TestLibraryWithTransientToken covers browsing and searching with a transient token, which the
// server knows locally, so only the trade uses the stored token.
func TestLibraryWithTransientToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	ctx := t.Context()

	transient, err := newFakeServer(t, fake).Transient(ctx)
	require.NoError(t, err)

	_, total, err := transient.Albums(ctx, "3", 0, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, total)

	_, err = transient.Children(ctx, "320")
	require.NoError(t, err)

	_, err = transient.Search(ctx, "album", 1)
	require.NoError(t, err)
	assert.Equal(t, 1, fake.StoredUses())
}

// TestListingItems covers reading a listing: fields hoisted onto the body fill in the items
// that lack them without overriding the ones that have them, directories join the items, and an
// item without a rating key is left out.
func TestListingItems(t *testing.T) {
	t.Parallel()

	raw := `{"MediaContainer":{"parentTitle":"Mezzanine","grandparentTitle":"Massive Attack","parentYear":1998,
		"parentIndex":1,"Metadata":[
			{"ratingKey":"7","type":"track","title":"Angel"},
			{"ratingKey":"8","type":"track","title":"Teardrop","parentTitle":"Single","parentIndex":2},
			{"type":"track","title":"All tracks"}],
		"Directory":[{"ratingKey":9,"type":"album","title":"Protection","parentTitle":"Massive Attack"}]}}`

	var result listing

	require.NoError(t, json.Unmarshal([]byte(raw), &result))

	items := result.MediaContainer.items()
	require.Equal(t, []string{"7", "8", "9"}, keysOf(items))

	// tests lists each listed item and the fields it should end up with.
	tests := []struct {
		// name names the case.
		name string
		// parent is the parent title the item should carry.
		parent string
		// artist is the artist the item should report.
		artist string
		// item is the listed item.
		item Metadata
		// year is the parent year the item should carry.
		year int
		// disc is the parent index the item should carry.
		disc int
	}{
		{name: "hoisted", parent: "Mezzanine", artist: "Massive Attack", item: items[0], year: 1998, disc: 1},
		{name: "own fields win", parent: "Single", artist: "Massive Attack", item: items[1], year: 1998, disc: 2},
		{name: "directory", parent: "Massive Attack", artist: "Massive Attack", item: items[2], year: 1998, disc: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.parent, tt.item.ParentTitle)
			assert.Equal(t, tt.artist, tt.item.Artist())
			assert.Equal(t, tt.year, tt.item.ParentYear)
			assert.Equal(t, tt.disc, tt.item.ParentIndex)
		})
	}
}

// TestMetadataArtist covers the artist of each type of item: an artist's name, an album's
// artist, and a track's own artist before its album artist.
func TestMetadataArtist(t *testing.T) {
	t.Parallel()

	// tests lists each type of item and the artist it should report.
	tests := []struct {
		// name names the case.
		name string
		// want is the artist.
		want string
		// item is the item.
		item Metadata
	}{
		{name: "artist", want: "Massive Attack", item: Metadata{Type: ItemArtist, Title: "Massive Attack"}},
		{name: "album", want: "Massive Attack", item: Metadata{Type: ItemAlbum, ParentTitle: "Massive Attack"}},
		{name: "track", want: "Massive Attack", item: Metadata{Type: ItemTrack, GrandparentTitle: "Massive Attack"}},
		{
			name: "featured track", want: "Massive Attack feat. Liz Fraser",
			item: Metadata{Type: ItemTrack, GrandparentTitle: "Massive Attack", OriginalTitle: "Massive Attack feat. Liz Fraser"},
		},
		{name: "untyped", want: "Massive Attack", item: Metadata{GrandparentTitle: "Massive Attack"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.Artist())
		})
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestChildren covers an artist's albums, an album's tracks and a track, which has none. Each
// child comes with its type and parent.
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
		// parent is the parent title every child should have.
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

// TestAlbumTracks covers an album's tracks in order with their files. What the server hoisted
// onto the listing is filled back in: the album, its rating key, its artist and its year.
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
		assert.Equal(t, flexString("320"), track.ParentRatingKey)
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

			_, _, err := server.Albums(t.Context(), key, &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, 1)
			require.ErrorIs(t, err, errBadKey)

			_, _, err = server.Artists(t.Context(), key, &catalog.ArtistQuery{}, 0, 1)
			require.ErrorIs(t, err, errBadKey)

			_, _, err = server.AllTracks(t.Context(), key, &catalog.TrackQuery{}, 0, 1)
			require.ErrorIs(t, err, errBadKey)

			_, err = server.Children(t.Context(), key)
			require.ErrorIs(t, err, errBadKey)

			_, err = server.Metadata(t.Context(), []string{"330", key})
			require.ErrorIs(t, err, errBadKey)
		})
	}
}

// TestExpiredToken covers the library calls reporting a refused token as [ErrExpired], which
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
			_, _, err := server.Albums(ctx, "3", &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, 1)

			return err
		}},
		{name: "artists", call: func(ctx context.Context) error {
			_, _, err := server.Artists(ctx, "3", &catalog.ArtistQuery{}, 0, 1)

			return err
		}},
		{name: "tracks", call: func(ctx context.Context) error {
			_, _, err := server.AllTracks(ctx, "3", &catalog.TrackQuery{}, 0, 1)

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
			_, err := server.Search(ctx, "3", "album", 1)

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
// server knows locally. Only the trade uses the stored token.
func TestLibraryWithTransientToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	ctx := t.Context()

	transient, err := newFakeServer(t, fake).Transient(ctx)
	require.NoError(t, err)

	_, total, err := transient.Albums(ctx, "3", &catalog.AlbumQuery{Sort: catalog.SortAdded}, 0, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, total)

	_, err = transient.Children(ctx, "320")
	require.NoError(t, err)

	_, err = transient.Search(ctx, "3", "album", 1)
	require.NoError(t, err)
	assert.Equal(t, 1, fake.StoredUses())
}

// TestListingItems covers reading a listing. Fields hoisted onto the body fill in the items
// that lack them without overriding the ones that have them. Directories join the items, and an
// item without a rating key is left out.
func TestListingItems(t *testing.T) {
	t.Parallel()

	raw := `{"MediaContainer":{"parentTitle":"Mezzanine","grandparentTitle":"Massive Attack","parentYear":1998,
		"parentIndex":1,"parentRatingKey":"6","grandparentRatingKey":"3","Metadata":[
			{"ratingKey":"7","type":"track","title":"Angel"},
			{"ratingKey":"8","type":"track","title":"Teardrop","parentTitle":"Single","parentIndex":2,
				"parentRatingKey":5,"grandparentRatingKey":4},
			{"type":"track","title":"All tracks"}],
		"Directory":[{"ratingKey":9,"type":"album","title":"Protection","parentTitle":"Massive Attack"}]}}`

	var result listResponse

	require.NoError(t, json.Unmarshal([]byte(raw), &result))

	items := result.MediaContainer.items()
	require.Equal(t, []string{"7", "8", "9"}, keysOf(items))

	// tests lists each listed item and the fields it should end up with.
	tests := []struct {
		// name names the case.
		name string
		// parent is the parent title the item should have.
		parent string
		// parentKey is the parent rating key the item should have.
		parentKey string
		// artistKey is the grandparent rating key the item should have.
		artistKey string
		// artist is the artist the item should report.
		artist string
		// item is the listed item.
		item Metadata
		// year is the parent year the item should have.
		year int
		// disc is the parent index the item should have.
		disc int
	}{
		{
			name: "hoisted", parent: "Mezzanine", parentKey: "6", artistKey: "3", artist: "Massive Attack", item: items[0],
			year: 1998, disc: 1,
		},
		{
			name: "own fields win", parent: "Single", parentKey: "5", artistKey: "4", artist: "Massive Attack",
			item: items[1],
			year: 1998, disc: 2,
		},
		{
			name: "directory", parent: "Massive Attack", parentKey: "6", artistKey: "3", artist: "Massive Attack",
			item: items[2],
			year: 1998, disc: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.parent, tt.item.ParentTitle)
			assert.Equal(t, flexString(tt.parentKey), tt.item.ParentRatingKey)
			assert.Equal(t, flexString(tt.artistKey), tt.item.GrandparentRatingKey)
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

// TestMetadataLastViewed covers when an item was last played, in epoch seconds, and an item the
// server says nothing of, as for one never played.
func TestMetadataLastViewed(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Unix(1791633600, 0), (&Metadata{LastViewedAt: 1791633600}).LastViewed())
	assert.True(t, (&Metadata{}).LastViewed().IsZero())
}

// TestMetadataLength covers an item's length in milliseconds, and the lengths that read as
// unknown: none, a negative one, and one too long for a duration, which would otherwise wrap.
func TestMetadataLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Minute, (&Metadata{Duration: 60_000}).Length())
	assert.Zero(t, (&Metadata{}).Length())
	assert.Zero(t, (&Metadata{Duration: -1}).Length())
	assert.Zero(t, (&Metadata{Duration: math.MaxInt64}).Length())
}

// TestLevelUnmarshal covers decoding the loudness values of an audio stream: numbers, numeric
// strings, null, text that is not a number, and a value the server leaves out. The stream
// decodes with each of them.
func TestLevelUnmarshal(t *testing.T) {
	t.Parallel()

	// tests lists each stream's JSON and the gain it decodes to.
	tests := []struct {
		// name names the case.
		name string
		// body is the stream's JSON.
		body string
		// want is the decoded gain.
		want Level
	}{
		{name: "number", body: `{"gain": -3.91}`, want: Level{Value: -3.91, Known: true}},
		{name: "string", body: `{"gain": "-3.91"}`, want: Level{Value: -3.91, Known: true}},
		{name: "padded string", body: `{"gain": " 0.5 "}`, want: Level{Value: 0.5, Known: true}},
		{name: "null", body: `{"gain": null}`, want: Level{}},
		{name: "text", body: `{"gain": "loud"}`, want: Level{}},
		{name: "object", body: `{"gain": {}}`, want: Level{}},
		{name: "absent", body: `{}`, want: Level{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stream Stream
			require.NoError(t, json.Unmarshal([]byte(tt.body), &stream))
			assert.Equal(t, tt.want, stream.Gain)
		})
	}
}

// TestLevelGet covers handing on a value the server sent, and nil for one it did not.
func TestLevelGet(t *testing.T) {
	t.Parallel()

	got := (&Level{Value: 0.98, Known: true}).Get()
	require.NotNil(t, got)
	assert.InDelta(t, 0.98, *got, 0)
	assert.Nil(t, (&Level{}).Get())
}

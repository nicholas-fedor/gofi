// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
)

// TestFromItem covers the favorites of a queue item. Those are the track with its snapshot, its
// album by its album ref, and its artist by name. It also covers the items that have none of a kind
// or are no favorite of it.
func TestFromItem(t *testing.T) {
	t.Parallel()

	item := song("Angel")

	track, err := fromItem(&item, KindTrack)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "/music/Angel.flac", Kind: KindTrack}, track.Key())
	assert.Equal(t, []any{"Angel", "Massive Attack", "Mezzanine", 1998, 6 * time.Minute},
		[]any{track.Title, track.Artist, track.Album, track.Year, track.Duration})

	album, err := fromItem(&item, KindAlbum)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum}, album.Key())
	assert.Equal(t, "Mezzanine", album.Title)
	assert.Equal(t, "Massive Attack", album.Artist)
	assert.Zero(t, album.Duration)

	artist, err := fromItem(&item, KindArtist)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack", Kind: KindArtist}, artist.Key())
	assert.Equal(t, "Massive Attack", artist.Title)
	assert.Empty(t, artist.Album)

	bare := item
	bare.AlbumRef, bare.Artist = "", ""

	// cases lists each item, kind, and the error it gets.
	cases := []struct {
		// name names the case.
		name string
		// item is the queue's current item.
		item queue.Item
		// kind is what of it to mark.
		kind Kind
		// want is the error.
		want error
	}{
		{name: "no album", item: bare, kind: KindAlbum, want: ErrNoAlbum},
		{name: "no artist", item: bare, kind: KindArtist, want: errNoArtist},
		{name: "station", item: item, kind: KindStation, want: errNotKept},
		{name: "any", item: item, kind: AnyKind, want: errBadKind},
		{name: "past the kinds", item: item, kind: 9, want: errBadKind},
		{
			name: "podcast album",
			item: queue.Item{Source: "podcast", Ref: "3", Title: "E", Album: "P", AlbumRef: "1"}, kind: KindAlbum,
			want: errNotKept,
		},
		{
			name: "radio", item: queue.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Live"},
			kind: KindTrack, want: errAddress,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := fromItem(&tc.item, tc.kind)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// TestFromItemArtistRef covers an artist marked from a server's track sharing one favorites key
// with the same artist the server's Artists view lists, and a track whose source lists no artists
// keeping its artist by name.
func TestFromItemArtistRef(t *testing.T) {
	t.Parallel()

	item := song("Angel")
	item.Source, item.Ref, item.ArtistRef = "subsonic:3", "s-1", "ar-9"

	fromTrack, err := fromItem(&item, KindArtist)
	require.NoError(t, err)

	listed := fromArtist(&catalog.Artist{Source: "subsonic:3", Ref: "ar-9", Name: "Massive Attack", Albums: 6})
	assert.Equal(t, listed.Key(), fromTrack.Key())
	assert.Empty(t, fromTrack.ArtistRef, "an artist is its own ref")

	track, err := fromItem(&item, KindTrack)
	require.NoError(t, err)
	assert.Equal(t, "ar-9", track.ArtistRef, "a track keeps its artist's ref")
	assert.Equal(t, "ar-9", track.AsTrack().ArtistRef)

	item.Source, item.ArtistRef = "youtube:1", ""

	byName, err := fromItem(&item, KindArtist)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "youtube:1", Ref: "Massive Attack", Kind: KindArtist}, byName.Key())
}

// TestFromListings covers the favorites of an album, an artist, and a station a listing shows, of
// which a station keeps its ID and when it was added, never its stream URL.
func TestFromListings(t *testing.T) {
	t.Parallel()

	album := FromAlbum(&catalog.Album{
		Source: "subsonic:3", Ref: "al-1", Title: "Dummy", Artist: "Portishead", ArtistRef: "ar-9",
		Year: 1994, Duration: 49 * time.Minute,
	})
	assert.Equal(t, Key{Source: "subsonic:3", Ref: "al-1", Kind: KindAlbum}, album.Key())
	assert.Equal(t, []any{"Dummy", "Portishead", 1994, 49 * time.Minute},
		[]any{album.Title, album.Artist, album.Year, album.Duration}, "an album keeps its length")
	assert.Equal(t, "ar-9", album.AsAlbum().ArtistRef, "an album keeps its artist's ref")

	artist := fromArtist(&catalog.Artist{Source: "subsonic:3", Ref: "ar-9", Name: "Portishead", Albums: 3})
	assert.Equal(t, Key{Source: "subsonic:3", Ref: "ar-9", Kind: KindArtist}, artist.Key())
	assert.Equal(t, "Portishead", artist.Title)

	station := FromStation(&stations.Station{
		ID: 7, Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad", Added: testNow,
	})
	assert.Equal(t, Key{Source: "radio", Ref: "7", Kind: KindStation}, station.Key())
	assert.Equal(t, "Groove Salad", station.Title)
	require.NoError(t, check(&station))
}

// TestCurrent covers the favorite of the current item.
//
// A track is as FromItem makes it. A radio stream is the station the user added with its address,
// as a track or a station. It has no album, and it is refused when the user did not add it.
func TestCurrent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	added, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	fav, err := lib.Current(ctx, new(song("Angel")), KindArtist)
	require.NoError(t, err)
	assert.Equal(t, KindArtist, fav.Kind)

	stream := queue.Item{Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "Groove Salad"}

	for _, kind := range []Kind{KindTrack, KindStation} {
		fav, err = lib.Current(ctx, &stream, kind)
		require.NoError(t, err)
		assert.Equal(t, Key{Source: "radio", Ref: strconv.FormatInt(added.ID, 10), Kind: KindStation}, fav.Key())
		assert.Equal(t, "Groove Salad", fav.Title)
	}

	_, err = lib.Current(ctx, &stream, KindAlbum)
	require.ErrorIs(t, err, errNotKept)

	browsed := queue.Item{Source: "radio", Ref: "https://radio.example/live?token=secret", Title: "Live"}

	_, err = lib.Current(ctx, &browsed, KindTrack)
	require.ErrorIs(t, err, stations.ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")

	fav, err = lib.station(ctx, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, strconv.FormatInt(added.ID, 10), fav.Ref)

	_, err = lib.station(ctx, "Drone Zone")
	require.ErrorIs(t, err, stations.ErrNoStation)
}

// TestShows covers the album and the track a favorite shows as, under its own source and ref.
func TestShows(t *testing.T) {
	t.Parallel()

	fav := Favorite{
		Added: time.Unix(10, 0), Source: "subsonic:3", Ref: "tr-1", Title: "Angel", Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "al-1", Year: 1998, Duration: 6 * time.Minute, Kind: KindTrack,
	}

	track := fav.AsTrack()
	assert.Equal(t, []string{"subsonic:3", "tr-1", "Angel", "Massive Attack", "Mezzanine", "al-1"},
		[]string{track.Source, track.Ref, track.Title, track.Artist, track.Album, track.AlbumRef})
	assert.Equal(t, 1998, track.Year)
	assert.Equal(t, 6*time.Minute, track.Duration)

	album := fav.AsAlbum()
	assert.Equal(t, []string{"subsonic:3", "tr-1", "Angel", "Massive Attack"},
		[]string{album.Source, album.Ref, album.Title, album.Artist})
	assert.Equal(t, time.Unix(10, 0), album.Added)
	assert.Zero(t, album.Tracks)
}

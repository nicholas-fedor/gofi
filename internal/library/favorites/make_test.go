// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestFromItem covers the favorites of a queue item: the track with its snapshot, its album by
// its album ref, its artist by name, and the items that have none of a kind or are no favorite
// of it.
func TestFromItem(t *testing.T) {
	t.Parallel()

	item := song("Angel")

	track, err := FromItem(&item, KindTrack)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "/music/Angel.flac", Kind: KindTrack}, track.Key())
	assert.Equal(t, []any{"Angel", "Massive Attack", "Mezzanine", 1998, 6 * time.Minute},
		[]any{track.Title, track.Artist, track.Album, track.Year, track.Duration})

	album, err := FromItem(&item, KindAlbum)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum}, album.Key())
	assert.Equal(t, "Mezzanine", album.Title)
	assert.Equal(t, "Massive Attack", album.Artist)
	assert.Zero(t, album.Duration)

	artist, err := FromItem(&item, KindArtist)
	require.NoError(t, err)
	assert.Equal(t, Key{Source: "local", Ref: "Massive Attack", Kind: KindArtist}, artist.Key())
	assert.Equal(t, "Massive Attack", artist.Title)
	assert.Empty(t, artist.Album)

	bare := item
	bare.AlbumRef, bare.Artist = "", ""

	// cases lists each item, kind and the error it gets.
	cases := []struct {
		// name names the case.
		name string
		// item is the item.
		item playback.Item
		// kind is what of it to mark.
		kind Kind
		// want is the error.
		want error
	}{
		{name: "no album", item: bare, kind: KindAlbum, want: ErrNoAlbum},
		{name: "no artist", item: bare, kind: KindArtist, want: ErrNoArtist},
		{name: "station", item: item, kind: KindStation, want: ErrNotKept},
		{name: "any", item: item, kind: AnyKind, want: ErrBadKind},
		{name: "past the kinds", item: item, kind: 9, want: ErrBadKind},
		{
			name: "podcast album",
			item: playback.Item{Source: "podcast", Ref: "3", Title: "E", Album: "P", AlbumRef: "1"}, kind: KindAlbum,
			want: ErrNotKept,
		},
		{
			name: "radio", item: playback.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Live"},
			kind: KindTrack, want: ErrAddress,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := FromItem(&tc.item, tc.kind)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// TestFromListings covers the favorites of an album, an artist and a station a listing shows:
// a station keeps its ID and when it was added, never its stream URL.
func TestFromListings(t *testing.T) {
	t.Parallel()

	album := FromAlbum(&sources.Album{
		Source: "navidrome:3", Ref: "al-1", Title: "Dummy", Artist: "Portishead",
		Year: 1994, Duration: 49 * time.Minute,
	})
	assert.Equal(t, Key{Source: "navidrome:3", Ref: "al-1", Kind: KindAlbum}, album.Key())
	assert.Equal(t, []any{"Dummy", "Portishead", 1994, 49 * time.Minute},
		[]any{album.Title, album.Artist, album.Year, album.Duration}, "an album keeps its length")

	artist := FromArtist(&sources.Artist{Source: "navidrome:3", Ref: "ar-9", Name: "Portishead", Albums: 3})
	assert.Equal(t, Key{Source: "navidrome:3", Ref: "ar-9", Kind: KindArtist}, artist.Key())
	assert.Equal(t, "Portishead", artist.Title)

	station := FromStation(&stations.Station{
		ID: 7, Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad", Added: testNow,
	})
	assert.Equal(t, Key{Source: "radio", Ref: "7", Kind: KindStation}, station.Key())
	assert.Equal(t, "Groove Salad", station.Title)
	assert.Equal(t, testNow, station.StationAdded)
	require.NoError(t, check(&station))
}

// TestCurrent covers the favorite of the current item: a track as FromItem makes it, and a radio
// stream, which is the station the user added with its address, as a track or a station, but
// has no album, and is refused when the user did not add it.
func TestCurrent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	added, err := stations.Add(ctx, lib.db, "Groove Salad", "https://ice.somafm.com/groovesalad")
	require.NoError(t, err)

	fav, err := lib.Current(ctx, new(song("Angel")), KindArtist)
	require.NoError(t, err)
	assert.Equal(t, KindArtist, fav.Kind)

	stream := playback.Item{Source: "radio", Ref: "https://ice.somafm.com/groovesalad", Title: "Groove Salad"}

	for _, kind := range []Kind{KindTrack, KindStation} {
		fav, err = lib.Current(ctx, &stream, kind)
		require.NoError(t, err)
		assert.Equal(t, Key{Source: "radio", Ref: strconv.FormatInt(added.ID, 10), Kind: KindStation}, fav.Key())
		assert.Equal(t, "Groove Salad", fav.Title)
	}

	_, err = lib.Current(ctx, &stream, KindAlbum)
	require.ErrorIs(t, err, ErrNotKept)

	browsed := playback.Item{Source: "radio", Ref: "https://radio.example/live?token=secret", Title: "Live"}

	_, err = lib.Current(ctx, &browsed, KindTrack)
	require.ErrorIs(t, err, stations.ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")

	fav, err = lib.Station(ctx, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, strconv.FormatInt(added.ID, 10), fav.Ref)

	_, err = lib.Station(ctx, "Drone Zone")
	require.ErrorIs(t, err, stations.ErrNoStation)
}

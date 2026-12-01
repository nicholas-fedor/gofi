// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestAddRemove covers marking and unmarking a favorite. Marking reports it fresh once and keeps
// the first snapshot when marked again. Unmarking reports it once.
func TestAddRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	fav := added(t, lib, song("Angel"), KindTrack)

	again := fav
	again.Title = "Angel (Remastered)"

	fresh, err := lib.add(ctx, &again)
	require.NoError(t, err)
	assert.False(t, fresh, "a favorite marked again is no fresh one")

	page, err := lib.List(ctx, KindTrack, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Angel", page.Items[0].Title, "the first snapshot stays")
	assert.Equal(t, testNow.Add(time.Second).Unix(), page.Items[0].Added.Unix())

	removed, err := lib.Remove(ctx, fav.Key())
	require.NoError(t, err)
	assert.True(t, removed)

	removed, err = lib.Remove(ctx, fav.Key())
	require.NoError(t, err)
	assert.False(t, removed, "a favorite is removed once")
}

// TestAddRefuses covers the favorites gofi does not keep:
//   - one of no kind or no source.
//   - one of gofi's own playlists.
//   - a ref that is an address.
//   - a radio stream as a track.
//   - a station by anything but its ID.
//   - a podcast's album.
func TestAddRefuses(t *testing.T) {
	t.Parallel()

	// cases lists each favorite and the error it gets.
	cases := []struct {
		// name names the case.
		name string
		// fav is the favorite.
		fav Favorite
		// want is the error.
		want error
	}{
		{name: "no kind", fav: Favorite{Source: "local", Ref: "/a.flac", Kind: AnyKind}, want: errBadKind},
		{name: "past the kinds", fav: Favorite{Source: "local", Ref: "/a.flac", Kind: 9}, want: errBadKind},
		{name: "no source", fav: Favorite{Source: "", Ref: "/a.flac", Kind: KindTrack}, want: errNotKept},
		{name: "no ref", fav: Favorite{Source: "local", Ref: "", Kind: KindTrack}, want: errNotKept},
		{name: "playlists", fav: Favorite{Source: "gofi", Ref: "1", Kind: KindTrack}, want: errNotKept},
		{
			name: "address", fav: Favorite{Source: "youtube:2", Ref: "https://example.com/?t=1", Kind: KindTrack},
			want: errAddress,
		},
		{name: "stream", fav: Favorite{Source: "radio", Ref: "7", Kind: KindTrack}, want: errNotKept},
		{name: "station name", fav: Favorite{Source: "radio", Ref: "Salad", Kind: KindStation}, want: errNotKept},
		{name: "station zero", fav: Favorite{Source: "radio", Ref: "0", Kind: KindStation}, want: errNotKept},
		{name: "station source", fav: Favorite{Source: "local", Ref: "7", Kind: KindStation}, want: errNotKept},
		{name: "podcast album", fav: Favorite{Source: "podcast", Ref: "3", Kind: KindAlbum}, want: errNotKept},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lib := testLibrary(t, queuetest.Empty)

			fresh, err := lib.add(t.Context(), &tc.fav)
			require.ErrorIs(t, err, tc.want)
			assert.False(t, fresh)
		})
	}
}

// TestAddKeepsNoAlbumAddress covers an album ref that is an address, which a favorite leaves
// out while it keeps the track.
func TestAddKeepsNoAlbumAddress(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	item := song("Angel")
	item.AlbumRef = "https://music.example/album/1?token=secret"
	added(t, lib, item, KindTrack)

	page, err := lib.List(ctx, AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Empty(t, page.Items[0].AlbumRef)
}

// TestAddKeepsArtistRef covers a track's artist ref coming back from the listing, and one that
// is an address being left out.
func TestAddKeepsArtistRef(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	kept, leaked := song("Angel"), song("Teardrop")
	kept.ArtistRef, leaked.ArtistRef = "ar-9", "https://music.example/artist/1?token=secret"
	added(t, lib, kept, KindTrack)
	added(t, lib, leaked, KindTrack)

	page, err := lib.List(ctx, AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	refs := map[string]string{}
	for _, fav := range page.Items {
		refs[fav.Title] = fav.ArtistRef
	}

	assert.Equal(t, map[string]string{"Angel": "ar-9", "Teardrop": ""}, refs)
}

// TestWritesFail covers changes to a closed database, which fail.
func TestWritesFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	require.NoError(t, lib.db.Close())

	fav, err := fromItem(new(song("Angel")), KindTrack)
	require.NoError(t, err)

	_, err = lib.add(ctx, &fav)
	require.Error(t, err)

	_, err = lib.Remove(ctx, fav.Key())
	require.Error(t, err)

	_, err = lib.List(ctx, AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.Error(t, err)

	_, err = lib.Is(ctx, []Key{fav.Key()})
	require.Error(t, err)
}

// TestStationNewID covers a station added after a favorite station was removed. It takes an ID of
// its own, so it is no favorite until marked. The removed station's favorite stays a favorite, as
// missing, beside its own.
func TestStationNewID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	lib.checker = NewStoreChecker(lib.db, os.Stat)

	drone, err := stations.NewLibrary(lib.db).AddStation(ctx, "Drone Zone", "https://ice.somafm.com/dronezone", stations.Details{})
	require.NoError(t, err)

	old := FromStation(&drone)
	fresh, err := lib.add(ctx, &old)
	require.NoError(t, err)
	require.True(t, fresh)

	require.NoError(t, stations.NewLibrary(lib.db).RemoveStation(ctx, "Drone Zone"))

	lush, err := stations.NewLibrary(lib.db).AddStation(ctx, "Lush", "https://ice.somafm.com/lush", stations.Details{})
	require.NoError(t, err)
	require.NotEqual(t, drone.ID, lush.ID, "a removed station's ID is never given again")

	later := FromStation(&lush)

	found, err := lib.Is(ctx, []Key{later.Key(), old.Key()})
	require.NoError(t, err)
	assert.Equal(t, map[Key]bool{old.Key(): true}, found, "the later station is no favorite")

	fresh, err = lib.add(ctx, &later)
	require.NoError(t, err)
	assert.True(t, fresh)

	page, err := lib.List(ctx, KindStation, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)

	byTitle := map[string]availability.Availability{}
	for _, fav := range page.Items {
		byTitle[fav.Title] = fav.Availability
	}

	assert.Equal(t, map[string]availability.Availability{"Lush": availability.Available, "Drone Zone": availability.Missing}, byTitle)
}

// TestToggle covers the favorite key's change, which goes by what the favorites say at the press:
//   - a row that is no favorite is marked.
//   - a row that is a favorite is unmarked.
//   - a library that cannot read fails.
func TestToggle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	angel := song("Angel")
	fav, err := fromItem(&angel, KindTrack)
	require.NoError(t, err)

	now, err := lib.Toggle(ctx, &fav)
	require.NoError(t, err)
	assert.True(t, now)

	found, err := lib.Is(ctx, []Key{fav.Key()})
	require.NoError(t, err)
	assert.True(t, found[fav.Key()])

	now, err = lib.Toggle(ctx, &fav)
	require.NoError(t, err)
	assert.False(t, now)

	found, err = lib.Is(ctx, []Key{fav.Key()})
	require.NoError(t, err)
	assert.False(t, found[fav.Key()])

	require.NoError(t, lib.db.Close())

	_, err = lib.Toggle(ctx, &fav)
	require.Error(t, err)
}

// TestOnChange covers telling of the changes to the favorites. An add and a remove that go through
// each tell of themselves once. One that changes nothing and a refused add tell nothing.
func TestOnChange(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	told := 0
	favs := testLibrary(t, queuetest.Empty)
	favs.OnChange(func() { told++ })

	item := song("Angel")

	fav, err := fromItem(&item, KindAlbum)
	require.NoError(t, err)

	added, err := favs.add(ctx, &fav)
	require.NoError(t, err)
	assert.True(t, added)

	added, err = favs.add(ctx, &fav)
	require.NoError(t, err)
	assert.False(t, added)
	assert.Equal(t, 1, told, "marking a favorite again changes nothing")

	removed, err := favs.Remove(ctx, fav.Key())
	require.NoError(t, err)
	assert.True(t, removed)
	assert.Equal(t, 2, told)

	removed, err = favs.Remove(ctx, fav.Key())
	require.NoError(t, err)
	assert.False(t, removed)
	assert.Equal(t, 2, told, "unmarking what is no favorite changes nothing")

	_, err = favs.add(ctx, &Favorite{Kind: KindAlbum})
	require.Error(t, err)
	assert.Equal(t, 2, told, "a refused change tells nothing")
}

// TestKinds covers the kinds' names, which round trip through ParseKind. It also covers the names
// no kind has. Any is among them, as it stands for every kind and is no kind of its own.
func TestKinds(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(Kinds()))

	for _, kind := range Kinds() {
		parsed, err := ParseKind(kind.String())
		require.NoError(t, err)
		assert.Equal(t, kind, parsed)

		names = append(names, kind.String())
	}

	assert.Equal(t, []string{"track", "album", "artist", "station"}, names)
	assert.Equal(t, "any", AnyKind.String())
	assert.Equal(t, "unknown", Kind(9).String())

	for _, name := range []string{"any", "playlist", "", "Track"} {
		_, err := ParseKind(name)
		require.ErrorIs(t, err, errBadKind, name)
	}
}

// TestKeys covers the key of each kind of row, which matches the key of the favorite it would
// be.
func TestKeys(t *testing.T) {
	t.Parallel()

	album := catalog.Album{Source: source.LocalKey, Ref: "Air\x1fMoon Safari", Title: "Moon Safari"}
	artist := catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}
	angel := song("Angel")

	track, err := fromItem(&angel, KindTrack)
	require.NoError(t, err)

	assert.Equal(t, track.Key(), TrackKey(angel.Source, angel.Ref))
	assert.Equal(t, new(FromAlbum(&album)).Key(), AlbumKey(&album))
	assert.Equal(t, new(fromArtist(&artist)).Key(), ArtistKey(&artist))
	assert.Equal(t, Key{Source: source.RadioKey, Ref: "12", Kind: KindStation}, stationKey(12))
	assert.Equal(t, Key{Source: source.RadioKey, Ref: "https://fip.example/s", Kind: KindStation},
		StreamKey("https://fip.example/s"))
}

// TestKeyStream covers which keys are a queued radio stream's: a stream's, but not a station's
// by its ID nor a track's.
func TestKeyStream(t *testing.T) {
	t.Parallel()

	assert.True(t, StreamKey("https://groove.example/stream").stream())
	assert.False(t, stationKey(7).stream())
	assert.False(t, TrackKey(source.LocalKey, "a.flac").stream())
}

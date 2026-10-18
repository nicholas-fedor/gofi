// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestAddRemove covers marking a favorite, which reports it fresh once and keeps the first
// snapshot when marked again, and unmarking it, which reports it once.
func TestAddRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	fav := added(t, lib, song("Angel"), KindTrack)

	again := fav
	again.Title = "Angel (Remastered)"

	fresh, err := lib.Add(ctx, &again)
	require.NoError(t, err)
	assert.False(t, fresh, "a favorite marked again is no fresh one")

	page, err := lib.List(ctx, KindTrack, sources.ListQuery{Offset: 0, Limit: 0})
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

// TestAddRefuses covers the favorites gofi does not keep: one of no kind or no source, one of
// gofi's own playlists, a ref that is an address, a radio stream as a track, a station by
// anything but its ID, and a podcast's album.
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
		{name: "no kind", fav: Favorite{Source: "local", Ref: "/a.flac", Kind: AnyKind}, want: ErrBadKind},
		{name: "past the kinds", fav: Favorite{Source: "local", Ref: "/a.flac", Kind: 9}, want: ErrBadKind},
		{name: "no source", fav: Favorite{Source: "", Ref: "/a.flac", Kind: KindTrack}, want: ErrNotKept},
		{name: "no ref", fav: Favorite{Source: "local", Ref: "", Kind: KindTrack}, want: ErrNotKept},
		{name: "playlists", fav: Favorite{Source: "gofi", Ref: "1", Kind: KindTrack}, want: ErrNotKept},
		{
			name: "address", fav: Favorite{Source: "youtube:2", Ref: "https://example.com/?t=1", Kind: KindTrack},
			want: ErrAddress,
		},
		{name: "stream", fav: Favorite{Source: "radio", Ref: "7", Kind: KindTrack}, want: ErrNotKept},
		{name: "station name", fav: Favorite{Source: "radio", Ref: "Salad", Kind: KindStation}, want: ErrNotKept},
		{name: "station zero", fav: Favorite{Source: "radio", Ref: "0", Kind: KindStation}, want: ErrNotKept},
		{name: "station source", fav: Favorite{Source: "local", Ref: "7", Kind: KindStation}, want: ErrNotKept},
		{name: "podcast album", fav: Favorite{Source: "podcast", Ref: "3", Kind: KindAlbum}, want: ErrNotKept},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lib := testLibrary(t)

			fresh, err := lib.Add(t.Context(), &tc.fav)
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
	lib := testLibrary(t)

	item := song("Angel")
	item.AlbumRef = "https://music.example/album/1?token=secret"
	added(t, lib, item, KindTrack)

	page, err := lib.List(ctx, AnyKind, sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Empty(t, page.Items[0].AlbumRef)
}

// TestWritesFail covers changes to a closed database, which fail.
func TestWritesFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	require.NoError(t, lib.db.Close())

	fav, err := FromItem(new(song("Angel")), KindTrack)
	require.NoError(t, err)

	_, err = lib.Add(ctx, &fav)
	require.Error(t, err)

	_, err = lib.Remove(ctx, fav.Key())
	require.Error(t, err)

	_, err = lib.List(ctx, AnyKind, sources.ListQuery{Offset: 0, Limit: 0})
	require.Error(t, err)

	_, err = lib.Is(ctx, []Key{fav.Key()})
	require.Error(t, err)
}

// TestStationReusedID covers a station favorite whose station was removed and whose ID a later
// station took: the later station is no favorite until marked, marking it replaces the old one
// as a fresh favorite, and it then lists as available, while marking it again is no fresh one.
func TestStationReusedID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	lib.UseChecker(NewChecker(lib.db, os.Stat))

	drone, err := stations.Add(ctx, lib.db, "Drone Zone", "https://ice.somafm.com/dronezone")
	require.NoError(t, err)

	old := FromStation(&drone)
	fresh, err := lib.Add(ctx, &old)
	require.NoError(t, err)
	require.True(t, fresh)

	require.NoError(t, stations.Remove(ctx, lib.db, "Drone Zone"))

	_, err = stations.Add(ctx, lib.db, "Lush", "https://ice.somafm.com/lush")
	require.NoError(t, err)
	exec(t, lib.db, `UPDATE radio_stations SET added = added + 3600 WHERE name = 'Lush'`)

	lush, err := stations.Find(ctx, lib.db, "Lush")
	require.NoError(t, err)
	require.Equal(t, drone.ID, lush.ID, "the removed station's ID is given again")

	later := FromStation(&lush)

	found, err := lib.Is(ctx, []Key{later.Key()})
	require.NoError(t, err)
	assert.Empty(t, found, "the later station is no favorite")

	fresh, err = lib.Add(ctx, &later)
	require.NoError(t, err)
	assert.True(t, fresh, "marking the later station replaces the old favorite")

	fresh, err = lib.Add(ctx, &later)
	require.NoError(t, err)
	assert.False(t, fresh)

	found, err = lib.Is(ctx, []Key{later.Key()})
	require.NoError(t, err)
	assert.Equal(t, map[Key]bool{later.Key(): true}, found)

	page, err := lib.List(ctx, KindStation, sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Lush", page.Items[0].Title)
	assert.Equal(t, playlists.Available, page.Items[0].Availability)
}

// TestToggle covers the favorite key's change: a row that is no favorite is marked, one that is
// is unmarked, as the favorites say it is at the press, and a library that cannot read fails.
func TestToggle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	angel := song("Angel")
	fav, err := FromItem(&angel, KindTrack)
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

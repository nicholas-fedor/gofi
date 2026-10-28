// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// titles returns the titles of a page of favorites, in order.
//
// Parameters:
//   - page: the page.
//
// Returns:
//   - []string: the titles.
func titles(page media.Page[Favorite]) []string {
	found := make([]string, 0, len(page.Items))
	for i := range page.Items {
		found = append(found, page.Items[i].Kind.String()+" "+page.Items[i].Title)
	}

	return found
}

// TestList covers listing the favorites newest first, of every kind and of one, a page at a
// time, with the kind's count as the total, an offset past the end, and a kind no favorite has.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	added(t, lib, song("Angel"), KindTrack)
	added(t, lib, song("Angel"), KindAlbum)
	added(t, lib, song("Teardrop"), KindTrack)
	added(t, lib, song("Angel"), KindArtist)
	added(t, lib, song("Inertia Creeps"), KindTrack)

	all, err := lib.List(ctx, AnyKind, media.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 5, all.Total)
	assert.Equal(t, []string{
		"track Inertia Creeps", "artist Massive Attack", "track Teardrop", "album Mezzanine", "track Angel",
	}, titles(all))

	first, err := lib.List(ctx, KindTrack, media.ListQuery{Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 3, first.Total)
	assert.Equal(t, []string{"track Inertia Creeps", "track Teardrop"}, titles(first))

	rest, err := lib.List(ctx, KindTrack, media.ListQuery{Offset: 2, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"track Angel"}, titles(rest), "a short page ends the listing")
	assert.Equal(t, availability.Available, rest.Items[0].Availability)

	past, err := lib.List(ctx, KindTrack, media.ListQuery{Offset: 9, Limit: 2})
	require.NoError(t, err)
	assert.Empty(t, past.Items)

	none, err := lib.List(ctx, KindStation, media.ListQuery{Offset: -1, Limit: 0})
	require.NoError(t, err)
	assert.Empty(t, none.Items)
	assert.Zero(t, none.Total)

	_, err = lib.List(ctx, Kind(9), media.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, ErrBadKind)
}

// TestFavoriteStations covers telling which stations are favorites by their IDs: a favorite
// station, one that is no favorite, and a library that cannot read.
func TestFavoriteStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	groove, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	dublab, err := stations.NewLibrary(lib.db).AddStation(ctx, "dublab", "https://dublab.example/stream", stations.Details{})
	require.NoError(t, err)

	fav := FromStation(&groove)
	_, err = lib.Add(ctx, &fav)
	require.NoError(t, err)

	found, err := lib.FavoriteStations(ctx, []int64{groove.ID, dublab.ID})
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{groove.ID: true}, found)

	require.NoError(t, lib.db.Close())

	_, err = lib.FavoriteStations(ctx, []int64{groove.ID})
	require.Error(t, err)
}

// TestIs covers telling which rows of a page are favorites in one query: a ref of raw bytes that
// is not UTF-8, the same ref of another kind, a ref of another source, and no rows at all.
func TestIs(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	raw := song("Angel")
	raw.Ref = "/music/\xff\xfe.flac"
	added(t, lib, raw, KindTrack)
	added(t, lib, song("Teardrop"), KindAlbum)

	keys := []Key{
		{Source: "local", Ref: raw.Ref, Kind: KindTrack},
		{Source: "local", Ref: raw.Ref, Kind: KindAlbum},
		{Source: "local", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum},
		{Source: "subsonic:3", Ref: "Massive Attack\x1fMezzanine", Kind: KindAlbum},
		{Source: "local", Ref: "/music/Teardrop.flac", Kind: KindTrack},
	}

	found, err := lib.Is(ctx, keys)
	require.NoError(t, err)
	assert.Equal(t, map[Key]bool{keys[0]: true, keys[2]: true}, found)

	found, err = lib.Is(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

// TestStreams covers which queued radio streams are favorite stations: a stream of a favorite
// station, one of a station that is no favorite, and one of no station the user added, which is
// left out, and a library that cannot read.
func TestStreams(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	groove, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	_, err = stations.NewLibrary(lib.db).AddStation(ctx, "dublab", "https://dublab.example/stream", stations.Details{})
	require.NoError(t, err)

	fav := FromStation(&groove)
	_, err = lib.Add(ctx, &fav)
	require.NoError(t, err)

	found, err := lib.Streams(ctx, []string{
		"https://groove.example/stream", "https://dublab.example/stream", "https://dead.example/air",
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{
		"https://groove.example/stream": true, "https://dublab.example/stream": false,
	}, found)

	require.NoError(t, lib.db.Close())

	_, err = lib.Streams(ctx, []string{"https://groove.example/stream"})
	require.Error(t, err)
}

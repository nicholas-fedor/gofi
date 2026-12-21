// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"sync/atomic"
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

// countingChecker marks every favorite available and counts the favorites it was asked about.
type countingChecker struct {
	// checked counts the favorites.
	checked atomic.Int64
}

// titles returns the titles of a page of favorites, in order.
//
// Parameters:
//   - page: the page.
//
// Returns:
//   - []string: the titles.
func titles(page catalog.Page[Favorite]) []string {
	found := make([]string, 0, len(page.Items))
	for i := range page.Items {
		found = append(found, page.Items[i].Kind.String()+" "+page.Items[i].Title)
	}

	return found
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

// TestFrom covers one page of a source's favorites of a kind:
//   - another source's and another kind's are left out.
//   - the page is newest first, with every match counted as its total.
//   - only the page's favorites are read and checked.
//   - a closed store fails.
func TestFrom(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)
	checker := &countingChecker{}
	lib.checker = checker

	for _, title := range []string{"Mezzanine", "Protection", "Blue Lines", "Heligoland"} {
		fav := FromAlbum(&catalog.Album{Source: source.LocalKey, Ref: title, Title: title, Duration: time.Hour})

		_, err := lib.add(ctx, &fav)
		require.NoError(t, err)
	}

	other := FromAlbum(&catalog.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	_, err := lib.add(ctx, &other)
	require.NoError(t, err)

	added(t, lib, song("Angel"), KindTrack)

	page, err := lib.From(ctx, KindAlbum, source.LocalKey, catalog.ListQuery{Offset: 1, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total)
	assert.Equal(t, []string{"album Blue Lines", "album Protection"}, titles(page), "newest first")
	assert.Equal(t, int64(2), checker.checked.Load(), "only the page's favorites are checked")

	require.NoError(t, lib.db.Close())

	_, err = lib.From(ctx, KindAlbum, source.LocalKey, catalog.ListQuery{})
	require.Error(t, err)
}

// TestList covers listing the favorites newest first, a page at a time:
//   - of every kind and of one, with the kind's count as the total.
//   - an offset past the end.
//   - a kind no favorite has.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	added(t, lib, song("Angel"), KindTrack)
	added(t, lib, song("Angel"), KindAlbum)
	added(t, lib, song("Teardrop"), KindTrack)
	added(t, lib, song("Angel"), KindArtist)
	added(t, lib, song("Inertia Creeps"), KindTrack)

	all, err := lib.List(ctx, AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 5, all.Total)
	assert.Equal(t, []string{
		"track Inertia Creeps", "artist Massive Attack", "track Teardrop", "album Mezzanine", "track Angel",
	}, titles(all))

	first, err := lib.List(ctx, KindTrack, catalog.ListQuery{Offset: 0, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, 3, first.Total)
	assert.Equal(t, []string{"track Inertia Creeps", "track Teardrop"}, titles(first))

	rest, err := lib.List(ctx, KindTrack, catalog.ListQuery{Offset: 2, Limit: 2})
	require.NoError(t, err)
	assert.Equal(t, []string{"track Angel"}, titles(rest), "a short page ends the listing")
	assert.Equal(t, availability.Available, rest.Items[0].Availability)

	past, err := lib.List(ctx, KindTrack, catalog.ListQuery{Offset: 9, Limit: 2})
	require.NoError(t, err)
	assert.Empty(t, past.Items)

	none, err := lib.List(ctx, KindStation, catalog.ListQuery{Offset: -1, Limit: 0})
	require.NoError(t, err)
	assert.Empty(t, none.Items)
	assert.Zero(t, none.Total)

	_, err = lib.List(ctx, Kind(9), catalog.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, errBadKind)
}

// TestFavoriteStations covers telling which stations are favorites by their IDs. The cases are a
// favorite station, one that is no favorite, and a library that cannot read.
func TestFavoriteStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	groove, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	dublab, err := stations.NewLibrary(lib.db).AddStation(ctx, "dublab", "https://dublab.example/stream", stations.Details{})
	require.NoError(t, err)

	fav := FromStation(&groove)
	_, err = lib.add(ctx, &fav)
	require.NoError(t, err)

	found, err := lib.FavoriteStations(ctx, []int64{groove.ID, dublab.ID})
	require.NoError(t, err)
	assert.Equal(t, map[int64]bool{groove.ID: true}, found)

	require.NoError(t, lib.db.Close())

	_, err = lib.FavoriteStations(ctx, []int64{groove.ID})
	require.Error(t, err)
}

// TestIs covers telling which rows of a page are favorites in one query. The rows are a ref of raw
// bytes that is not UTF-8, the same ref of another kind, a ref of another source, and none at all.
func TestIs(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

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

// TestIsStreams covers the keys of queued radio streams, each a favorite while its station is:
//   - a stream of a favorite station, asked with that station's own key.
//   - one of a station that is no favorite.
//   - a stream of no station the user added, which is no favorite.
//   - a library that cannot read.
func TestIsStreams(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	groove, err := stations.NewLibrary(lib.db).AddStation(ctx, "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	_, err = stations.NewLibrary(lib.db).AddStation(ctx, "dublab", "https://dublab.example/stream", stations.Details{})
	require.NoError(t, err)

	fav := FromStation(&groove)
	_, err = lib.add(ctx, &fav)
	require.NoError(t, err)

	found, err := lib.Is(ctx, []Key{
		StreamKey("https://groove.example/stream"), StreamKey("https://dublab.example/stream"),
		StreamKey("https://dead.example/air"), fav.Key(),
	})
	require.NoError(t, err)
	assert.Equal(t, map[Key]bool{StreamKey("https://groove.example/stream"): true, fav.Key(): true}, found)

	require.NoError(t, lib.db.Close())

	_, err = lib.Is(ctx, []Key{StreamKey("https://groove.example/stream")})
	require.Error(t, err)
}

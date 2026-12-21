// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// everyFavorite is a check that finds every favorite available, so the tests do not depend on the
// disk.
type everyFavorite struct{}

// listsRig holds gofi's own lists of a fresh database and the libraries they list.
type listsRig struct {
	// db is the database.
	db *store.Store
	// own keeps the user's playlists, which tell their entries apart as goneTitles does.
	own *playlists.Library
	// favs keeps the favorites.
	favs *favorites.Library
	// plays keeps the plays.
	plays *history.Log
}

// Every favorite of the tests can play.
var _ favorites.Checker = everyFavorite{}

// Check marks every favorite available.
//
// Parameters:
//   - _: unused.
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (everyFavorite) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	return make([]availability.Availability, len(favs)), nil
}

// newListsRig returns the libraries of a fresh database, closed when the test ends, whose playlists
// find B's source gone.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
func newListsRig(t *testing.T) *listsRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	own := playlists.NewLibrary(db, queuetest.Empty, goneTitles{"B": true})

	favs := favorites.NewLibrary(db, queuetest.Empty, everyFavorite{})

	return &listsRig{db: db, own: own, favs: favs, plays: history.NewLog(db)}
}

// favor marks the favorite of an item of a kind.
//
// Parameters:
//   - t: the test.
//   - item: the item.
//   - kind: what of it to mark.
func (r *listsRig) favor(t *testing.T, item queue.Item, kind favorites.Kind) {
	t.Helper()

	fav, err := r.favs.Current(t.Context(), &item, kind)
	require.NoError(t, err)

	_, err = r.favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)
}

// played records a play of an item that started ago before now.
//
// Parameters:
//   - t: the test.
//   - item: what played.
//   - ago: how long ago the play started.
func (r *listsRig) played(t *testing.T, item queue.Item, ago time.Duration) {
	t.Helper()

	require.NoError(t, r.plays.Record(t.Context(), &history.Heard{
		Started: time.Now().Add(-ago), StreamTitle: "", Item: item, Heard: 30 * time.Second,
	}))
}

// TestListsRows covers gofi's own lists as the Playlists view lists them, page by page:
//   - Favorites, with how many tracks it has and their length.
//   - Recently played counts the plays and adds up their length.
//   - the user's playlists.
//
// It also covers the tracks each list plays.
func TestListsRows(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	r := newListsRig(t)

	r.favor(t, songItem("A"), favorites.KindTrack)
	r.favor(t, songItem("C"), favorites.KindTrack)
	r.favor(t, songItem("A"), favorites.KindAlbum)
	r.played(t, songItem("A"), time.Minute)

	_, err := r.own.Create(ctx, "Late Night")
	require.NoError(t, err)
	_, err = r.own.Add(ctx, "Late Night", []queue.Item{songItem("A"), songItem("B")})
	require.NoError(t, err)

	lists := NewLists(r.own, r.favs, r.plays)

	page, err := lists.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: playlists.DefaultSort})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, 3, page.Total)
	assert.Equal(t, builtInList(FavoritesRef, FavoritesTitle, 2, 8*time.Minute), page.Items[0])
	assert.Equal(t, builtInList(RecentRef, RecentTitle, 1, 4*time.Minute), page.Items[1])
	assert.Equal(t, "Late Night", page.Items[2].Title)

	page, err = lists.Playlists(ctx, catalog.PlaylistQuery{Offset: 1, Limit: 1, Sort: playlists.DefaultSort})
	require.NoError(t, err)
	assert.Equal(t, []string{RecentTitle}, []string{page.Items[0].Title})

	tracks, err := lists.PlaylistTracks(ctx, FavoritesRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"C", "A"}, []string{tracks[0].Title, tracks[1].Title}, "newest first")

	tracks, err = lists.PlaylistTracks(ctx, RecentRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"A"}, []string{tracks[0].Title})

	tracks, err = lists.PlaylistTracks(ctx, page.Items[0].Ref)
	require.NoError(t, err)
	assert.Equal(t, []string{"A"}, []string{tracks[0].Title}, "Recently played by its ref")

	late, err := r.own.Find(ctx, "Late Night")
	require.NoError(t, err)

	tracks, err = lists.PlaylistTracks(ctx, Ref(late.ID))
	require.NoError(t, err)
	assert.Equal(t, []string{"A"}, []string{tracks[0].Title}, "the entry that cannot play is left out")

	tracks, err = lists.PlaylistTracks(ctx, "bogus")
	require.Error(t, err, "a ref of no list is refused")
	assert.Nil(t, tracks)

	favs, err := lists.Favorites(ctx)
	require.NoError(t, err)
	assert.Len(t, favs, 3, "the Favorites detail lists every kind")
}

// TestListsOrder covers gofi's own lists in each order gofi offers. Favorites and Recently played
// stay first, and the user's playlists follow in the order asked for, either way.
func TestListsOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	r := newListsRig(t)

	for _, name := range []string{"Late Night", "Bristol Sound"} {
		_, err := r.own.Create(ctx, name)
		require.NoError(t, err)
	}

	_, err := r.own.Add(ctx, "Late Night", []queue.Item{songItem("A")})
	require.NoError(t, err)

	lists := NewLists(r.own, r.favs, r.plays)

	// tests lists each order with the titles it lists.
	tests := []struct {
		// name names the case.
		name string
		// want are the titles in order.
		want []string
		// order is what the page is asked for in.
		order catalog.PlaylistSort
		// reversed reports whether the order runs the other way.
		reversed bool
	}{
		{name: "name", order: catalog.PlaylistName, want: []string{"Bristol Sound", "Late Night"}},
		{name: "tracks", order: catalog.PlaylistTracks, want: []string{"Late Night", "Bristol Sound"}},
		{name: "name reversed", order: catalog.PlaylistName, reversed: true, want: []string{"Late Night", "Bristol Sound"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := lists.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: tt.order, Reversed: tt.reversed})
			require.NoError(t, err)

			titles := make([]string, 0, len(page.Items))
			for i := range page.Items {
				titles = append(titles, page.Items[i].Title)
			}

			assert.Equal(t, append([]string{FavoritesTitle, RecentTitle}, tt.want...), titles)
		})
	}
}

// TestListsWithout covers gofi's own lists while gofi keeps no favorites and no plays, which list
// the user's playlists alone. It also covers a database that fails, which fails each listing.
func TestListsWithout(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	r := newListsRig(t)

	_, err := r.own.Create(ctx, "Late Night")
	require.NoError(t, err)

	alone := NewLists(r.own, nil, nil)

	page, err := alone.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: playlists.DefaultSort})
	require.NoError(t, err)
	assert.Equal(t, 1, page.Total)

	favs, err := alone.Favorites(ctx)
	require.NoError(t, err)
	assert.Empty(t, favs)

	plays, err := alone.Recent(ctx)
	require.NoError(t, err)
	assert.Empty(t, plays.Plays)

	require.NoError(t, r.db.Close())

	every := NewLists(r.own, r.favs, r.plays)

	for _, ref := range []string{FavoritesRef, RecentRef, "1"} {
		_, err = every.PlaylistTracks(ctx, ref)
		require.Error(t, err, ref)
	}

	_, err = every.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: playlists.DefaultSort})
	require.Error(t, err)

	_, err = alone.Playlists(ctx, catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: playlists.DefaultSort})
	require.Error(t, err)

	_, err = NewLists(r.own, nil, r.plays).builtIns(ctx)
	require.Error(t, err)
}

// TestBuiltIn covers the refs of the built-in lists, which no playlist of the user's takes.
func TestBuiltIn(t *testing.T) {
	t.Parallel()

	assert.True(t, BuiltIn(FavoritesRef))
	assert.True(t, BuiltIn(RecentRef))
	assert.False(t, BuiltIn("1"))
}

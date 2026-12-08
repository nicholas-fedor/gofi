// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// favoredRow presses the favorite key and returns the one favorite it marked.
//
// It presses the key again afterwards to unmark it, which lets the next step start with no
// favorites. It fails the test when the key marks no favorite.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - favorites.Favorite: the favorite the key marked.
func (r *listsRig) favoredRow(t *testing.T) favorites.Favorite {
	t.Helper()

	r.Press(keymap.Favorite)
	defer r.Press(keymap.Favorite)

	page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 1, "the favorite key marks the row under the cursor")

	return page.Items[0]
}

// noRow presses the favorite key and reports whether it did nothing.
//
// The key did nothing when it marked no favorite and showed no toast.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - bool: whether the key did nothing.
func (r *listsRig) noRow(t *testing.T) bool {
	t.Helper()

	toasts := r.Toasts()

	r.Press(keymap.Favorite)

	page, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	return len(page.Items) == 0 && assert.ObjectsAreEqual(toasts, r.Toasts())
}

// unfavoredRow presses the favorite key on a favorite and returns the one favorite it unmarked.
//
// It fails the test when the key unmarks other than one favorite.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - favorites.Favorite: the favorite the key unmarked.
func (r *listsRig) unfavoredRow(t *testing.T) favorites.Favorite {
	t.Helper()

	before, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	r.Press(keymap.Favorite)

	after, err := r.favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)

	gone := slices.DeleteFunc(before.Items, func(fav favorites.Favorite) bool {
		return slices.ContainsFunc(after.Items, func(kept favorites.Favorite) bool { return kept.Key() == fav.Key() })
	})
	require.Len(t, gone, 1, "the favorite key unmarks the favorite under the cursor")

	return gone[0]
}

// TestActionRow covers the row each view's cursor is on, which the favorite and add to playlist
// keys act on:
//   - an album of the Albums tab.
//   - a track of its detail.
//   - a station of the Radio view.
//   - the current item while the Now playing view shows.
//   - none on the views and covers that have no such row.
func TestActionRow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newListsRig(t)
		r.files.Tracks = library.DetailTracks()

		row := r.favoredRow(t)
		assert.Equal(t, favorites.KindAlbum, row.Kind)
		assert.Equal(t, r.files.Listing[0].Title, row.Title)

		r.Press(keymap.Enter)

		row = r.favoredRow(t)
		assert.Equal(t, favorites.KindTrack, row.Kind)
		assert.Equal(t, "Angel", row.Title)

		r.Update(panelview.OpenAlbumMsg{Album: r.files.Listing[0]})
		assert.True(t, r.noRow(t), "a detail with no track is on no row")

		for _, view := range []panelview.TabNumber{panelview.TabQueue, panelview.TabSources, panelview.TabPlaylists, panelview.TabRadio} {
			r.Press(view.Key())
			assert.True(t, r.noRow(t), "%v has no row under its cursor here", view)
		}

		_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "FIP", "https://fip.example", stations.Details{})
		require.NoError(t, err)

		r.Press(keymap.Refresh)
		require.Contains(t, r.Frame(), "Radio 1 station")

		row = r.favoredRow(t)
		assert.Equal(t, favorites.KindStation, row.Kind)

		r.Press(keymap.Search)
		require.Contains(t, r.Lines()[0], "gofi › Search")
		assert.True(t, r.noRow(t), "the Search view acts on no row")

		closeSearch(t, r.Rig)
		r.Press(keymap.NowPlaying)
		require.Contains(t, r.Lines()[0], "gofi › Now playing")

		assert.True(t, r.noRow(t), "nothing plays")

		stream := stations.Item("FIP", "https://fip.example", "", "", 0)
		r.Send(live.StateMsg(playback.State{Queue: []queue.Entry{{Item: stream, ID: 1}}, Current: 1}))

		row = r.favoredRow(t)
		assert.Equal(t, favorites.KindStation, row.Kind)
		assert.Equal(t, "FIP", row.Title)
	})
}

// TestSearchPlaylistRow covers a playlist found by a search, on which neither the favorite key
// nor the add to playlist key does anything.
func TestSearchPlaylistRow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		found := catalog.Results{Playlists: []catalog.Playlist{{Source: accountstest.YouTubeKey, Ref: "PL1", Title: "Bristol"}}}

		youtube := rig.Over(rig.ListingBrowser(accountstest.YouTubeKey, 0, 0))[0]
		youtube.Searcher = &library.Searcher{Reply: library.AnswerWith(0, found, nil)}
		youtube.Key, youtube.Name, youtube.Kind = accountstest.YouTubeKey, "YouTube", "youtube"

		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })

		favs, own := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat)), playlists.NewLibrary(db, queuetest.Empty, availability.New(db, os.Stat))

		r := rig.New(t, &rig.Config{
			Sources: []source.Connection{youtube},
			Options: func(opts *assembly.Options) { opts.Favorites, opts.Playlists = favs, own },
		})
		r.Size(120, 36)

		searched(t, r, "bristol")
		r.Press(keymap.Down)
		require.Contains(t, r.CursorTexts("Search"), "Bristol")

		before := r.Frame()

		r.Press(keymap.Favorite, keymap.AddTo)
		assert.Equal(t, before, r.Frame(), "neither key does anything on a playlist")

		page, err := favs.List(t.Context(), favorites.AnyKind, catalog.ListQuery{Offset: 0, Limit: 0})
		require.NoError(t, err)
		assert.Empty(t, page.Items)
	})
}

// TestListsActionRow covers the rows of Favorites and Recently played:
//   - a favorite of any kind.
//   - a play, where a station's play is of the station kind.
//   - the list of playlists, which has no row the keys act on.
func TestListsActionRow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		favs, station := favoritesRig(t)
		favs.Press(keymap.Down, keymap.Down)
		require.Contains(t, favs.CursorTexts("Favorites"), station.Name)

		row := favs.unfavoredRow(t)
		assert.Equal(t, favorites.KindStation, row.Kind)
		assert.Equal(t, station.Name, row.Title)

		recent := newListsRig(t)

		played, err := stations.NewLibrary(recent.db).AddStation(t.Context(), "NTS Radio 1", "https://nts.example/1", stations.Details{})
		require.NoError(t, err)

		recent.played(t, new(queue.ItemOf(library.LocalTrack("Angel"))), time.Hour)
		recent.played(t, new(stations.Item(played.Name, played.URL, "", "", 0)), time.Minute)

		recent.openOwnLists(t)
		assert.True(t, recent.noRow(t), "the list of playlists has no row the keys act on")

		recent.Press(keymap.Down, keymap.Enter)
		require.Contains(t, recent.Lines()[0], "gofi › Playlists › Recently played")
		require.Contains(t, recent.CursorTexts("Recently played"), played.Name)

		row = recent.favoredRow(t)
		assert.Equal(t, favorites.KindStation, row.Kind)
		assert.Equal(t, played.Name, row.Title)

		recent.Press(keymap.Down)
		require.Contains(t, recent.CursorTexts("Recently played"), "Angel")

		row = recent.favoredRow(t)
		assert.Equal(t, favorites.KindTrack, row.Kind)
		assert.Equal(t, "Angel", row.Title)
	})
}

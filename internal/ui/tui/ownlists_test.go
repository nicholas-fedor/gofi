// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestOwnListsRows covers gofi's own lists as the Playlists view lists them: Favorites, which
// counts the favorite tracks and their length, Recently played, which counts the plays, and the
// user's playlists, page by page, and the row that creates a playlist after them.
func TestOwnListsRows(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	angel, teardrop := localTrack("Angel"), localTrack("Teardrop")

	for _, track := range []sources.Track{angel, teardrop} {
		item := track.Item()
		fav, err := favorites.FromItem(&item, favorites.KindTrack)
		require.NoError(t, err)
		r.favor(t, fav)
	}

	r.favor(t, favorites.FromAlbum(&r.files.listing[0]))
	r.played(t, new(angel.Item()), time.Minute)
	r.playlist(t, "Late Night", angel.Item())

	lists := ownLists{own: r.own, lists: gofi.NewSource(r.own), favs: r.favs, plays: r.plays}

	page, err := lists.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, 3, page.Total)
	assert.Equal(t, ownList(favoritesRef, favoritesTitle, 2, 2*designtest.MinSec(5, 0)), page.Items[0])
	assert.Equal(t, ownList(recentRef, recentTitle, 1, 0), page.Items[1])
	assert.Equal(t, "Late Night", page.Items[2].Title)

	page, err = lists.Playlists(t.Context(), sources.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, []string{recentTitle}, []string{page.Items[0].Title})

	r.openOwnLists(t)

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop], "╭─ Playlists 3 ──")
	assert.Contains(t, rows[fullTop+3], favoritesTitle)
	assert.Contains(t, rows[fullTop+4], recentTitle)
	assert.Contains(t, rows[fullTop+6], newPlaylistCopy)
	assert.Contains(t, rows[len(rows)-7], "1–3 of 3", "the counter leaves out the row that creates a playlist")

	tracks, err := lists.PlaylistTracks(t.Context(), favoritesRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"Teardrop", "Angel"}, []string{tracks[0].Title, tracks[1].Title}, "newest first")

	tracks, err = lists.PlaylistTracks(t.Context(), recentRef)
	require.NoError(t, err)
	assert.Equal(t, []string{"Angel"}, []string{tracks[0].Title})

	tracks, err = lists.PlaylistTracks(t.Context(), "bogus")
	require.Error(t, err, "a ref of no list is refused")
	assert.Nil(t, tracks)
}

// TestOwnListsWithout covers gofi's own lists while gofi keeps no favorites and no plays, which
// list the user's playlists alone, and a database that fails, which fails each listing.
func TestOwnListsWithout(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.playlist(t, "Late Night")

	alone := ownLists{own: r.own, lists: gofi.NewSource(r.own), favs: nil, plays: nil}

	page, err := alone.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 1, page.Total)

	favs, err := alone.favorites(t.Context())
	require.NoError(t, err)
	assert.Empty(t, favs)

	plays, err := alone.recent(t.Context())
	require.NoError(t, err)
	assert.Empty(t, plays.plays)

	require.NoError(t, r.db.Close())

	every := ownLists{own: r.own, lists: gofi.NewSource(r.own), favs: r.favs, plays: r.plays}

	for _, ref := range []string{favoritesRef, recentRef, "1"} {
		_, err = every.PlaylistTracks(t.Context(), ref)
		require.Error(t, err, ref)
	}

	_, err = every.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.Error(t, err)

	_, err = alone.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.Error(t, err)

	_, err = (ownLists{own: r.own, lists: gofi.NewSource(r.own), favs: nil, plays: r.plays}).builtIns(t.Context())
	require.Error(t, err)
}

// TestOwnListsPlay covers playing Favorites from the Playlists view's list and from its detail:
// a plays its favorite tracks that can play, newest first, naming Favorites as where they were
// queued from, and enter on a track in the detail plays them from it.
func TestOwnListsPlay(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	var queued []playback.Item

	for _, title := range []string{"Angel", "Teardrop"} {
		item := localTrack(title).Item()
		fav, err := favorites.FromItem(&item, favorites.KindTrack)
		require.NoError(t, err)
		r.favor(t, fav)

		item.From = playback.Origin{Source: sources.PlaylistsKey, Ref: favoritesRef}
		queued = append([]playback.Item{item}, queued...)
	}

	r.openOwnLists(t)

	for i := range queued {
		queued[i].Format, queued[i].Gain = playback.Format{}, playback.Gain{}
	}

	r.ctrl.EXPECT().Add(mock.Anything, queued).Return(nil).Once()
	r.key(t, keymap.Add)

	r.ctrl.EXPECT().Play(mock.Anything, queued, 1).Return(nil).Once()
	r.key(t, keymap.Enter)
	require.NotNil(t, r.m.view.lists.shelf.detail)
	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)
}

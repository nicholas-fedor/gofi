// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestPlaylistLister covers the fake playlists. It checks the pages of the listing, the tracks of a
// playlist by its Ref or of any other, the built-in lists' rows, what the fake records, and its
// failures.
func TestPlaylistLister(t *testing.T) {
	t.Parallel()

	lister := &PlaylistLister{
		Listing: YouTubePlaylistRows(), Tracks: LikedTracks()[:2],
		ByRef: map[string][]catalog.Track{"PLboard01": LikedTracks()[:1]}, Favs: BoardFavorites()[:1], Plays: BoardPlays(),
	}

	page, err := lister.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 12, Limit: 5, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)
	assert.Equal(t, accounts.YouTubePlaylists, page.Total)

	every, err := lister.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 0, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Len(t, every.Items, accounts.YouTubePlaylists)

	tracks, err := lister.PlaylistTracks(t.Context(), "PLboard01")
	require.NoError(t, err)
	assert.Len(t, tracks, 1)

	tracks, err = lister.PlaylistTracks(t.Context(), LikedRef)
	require.NoError(t, err)
	assert.Len(t, tracks, 2)
	assert.Equal(t, []string{"PLboard01", LikedRef}, lister.Asked)
	assert.Len(t, lister.Pages, 2)

	favs, err := lister.Favorites(t.Context())
	require.NoError(t, err)
	assert.Len(t, favs, 1)

	plays, err := lister.Recent(t.Context())
	require.NoError(t, err)
	assert.Len(t, plays.Plays, PlayCount)

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = lister.PlaylistTracks(ended, LikedRef)
	require.ErrorIs(t, err, context.Canceled)

	lister.Err = errors.New("offline")

	_, err = lister.Playlists(t.Context(), catalog.PlaylistQuery{})
	require.Error(t, err)

	_, err = lister.Favorites(t.Context())
	require.Error(t, err)

	_, err = lister.Recent(t.Context())
	require.Error(t, err)
}

// TestPlaylistLibrary covers the fake library. It checks a playlist's entries and the items of
// those that can play, a playlist it has no entries for, the changes it records, and its failures.
func TestPlaylistLibrary(t *testing.T) {
	t.Parallel()

	lib := &PlaylistLibrary{
		Rows:   map[int64][]playlists.Entry{LateNightID: LateNightEntries()},
		Listed: []playlists.Playlist{named("Late Night")},
	}

	page, err := lib.Entries(t.Context(), LateNightID, catalog.ListQuery{})
	require.NoError(t, err)
	assert.Equal(t, LateNightTracks, page.Total)

	items, skipped, err := lib.Items(t.Context(), LateNightID)
	require.NoError(t, err)
	assert.Equal(t, LateNightTracks, len(items)+skipped)
	assert.Positive(t, skipped, "the entries of the removed server are left out")

	_, err = lib.Entries(t.Context(), 99, catalog.ListQuery{})
	require.ErrorIs(t, err, playlists.ErrNoPlaylist)

	listed, err := lib.List(t.Context(), catalog.PlaylistName)
	require.NoError(t, err)
	assert.Len(t, listed, 1)
	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistName}, lib.Orders)

	added, err := lib.Add(t.Context(), "Late Night", []queue.Item{{Title: "Angel"}})
	require.NoError(t, err)
	assert.Equal(t, "Late Night", added.Playlist.Name)

	_, err = lib.Remove(t.Context(), "Late Night", []int{2})
	require.NoError(t, err)
	_, err = lib.Move(t.Context(), "Late Night", 1, 2)
	require.NoError(t, err)
	_, err = lib.Delete(t.Context(), LateNightID, 3)
	require.NoError(t, err)

	assert.Len(t, lib.Added["Late Night"], 1)
	assert.Equal(t, []string{"Late Night [2]"}, lib.Removed)
	assert.Equal(t, []string{"Late Night 1 2"}, lib.Moved)
	assert.Equal(t, []int64{LateNightID}, lib.Deleted)

	lib.Err = errors.New("locked")

	_, err = lib.Add(t.Context(), "Late Night", nil)
	require.Error(t, err)
	_, err = lib.Remove(t.Context(), "Late Night", nil)
	require.Error(t, err)
	_, err = lib.Move(t.Context(), "Late Night", 0, 1)
	require.Error(t, err)
	_, err = lib.Delete(t.Context(), LateNightID, LateNightTracks)
	require.Error(t, err)
	_, err = lib.List(t.Context(), catalog.PlaylistName)
	require.Error(t, err)
	_, _, err = lib.Items(t.Context(), LateNightID)
	require.Error(t, err)
}

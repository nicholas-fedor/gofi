// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// refreshingPlaylists is a server's browser that keeps its answers, as the listing cache does,
// and counts how often it drops them.
type refreshingPlaylists struct {
	*fakePlaylists

	// refreshed counts the calls to Refresh.
	refreshed int
}

// Refresh counts the call.
func (r *refreshingPlaylists) Refresh() {
	r.refreshed++
}

// TestPlaylistsState covers the Playlists view's own generation: show lists another source from
// its first playlist, empties the listing and closes the detail, and starts a generation that
// cancels the requests of the one before it.
func TestPlaylistsState(t *testing.T) {
	t.Parallel()

	lists := newPlaylistsState(t.Context())
	before, gen := lists.generation()

	assert.True(t, lists.shelf.playlists)
	assert.Empty(t, lists.key)

	deliver(lists.shelf.albums, 0, boardPlaylistPage())
	lists.shelf.albumList = paging.Position{Cursor: 3, Offset: 1}
	lists.shelf.detail = likedMusicDetail(t)

	lists.show(&Source{Key: designtest.ServerKey, Name: boardServerName})

	after, next := lists.generation()
	length, more := lists.shelf.albums.Length()

	assert.Equal(t, designtest.ServerKey, lists.key)
	assert.Equal(t, boardServerName, lists.shelf.source)
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, lists.shelf.albumList)
	assert.Nil(t, lists.shelf.detail)
	assert.Zero(t, length)
	assert.True(t, more, "the new listing has not loaded")
	assert.Equal(t, gen+1, next)
	require.ErrorIs(t, before.Err(), context.Canceled)
	require.NoError(t, after.Err())
}

// TestPlaylistSourceSet covers the source set's side of the Playlists view: its sources in the
// menu's order, gofi first and YouTube after the servers, a source found by key, the counts of
// playlists apart from the counts of albums, the status a playlist call reports, and a refresh
// of one source's cache.
func TestPlaylistSourceSet(t *testing.T) {
	t.Parallel()

	server := &refreshingPlaylists{fakePlaylists: newFakePlaylists()}
	files := Source{Browser: listingBrowser(sources.LocalKey, 0, 0), Key: sources.LocalKey, Name: localName}
	set := newSourceSet(t.Context(), []Source{
		files, youtubeLister(newFakePlaylists()), {Browser: server, Lists: server, Key: "subsonic:1", Name: "Zeta"},
	})

	assert.NotEqual(t, sources.PlaylistsKey, set.playlistSources()[0].Key, "no gofi without its library")

	set.own = ownSource(&Options{Playlists: ownLibrary(t)})

	keys := make([]string, 0, len(set.list)+1)
	for _, src := range set.playlistSources() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{sources.PlaylistsKey, "subsonic:1", boardYouTubeKey}, keys, "the local files keep no playlists")

	src, ok := set.playlistSource(boardYouTubeKey)
	require.True(t, ok)
	assert.Equal(t, youtubeDisplay, src.Name)

	_, ok = set.playlistSource(sources.LocalKey)
	assert.False(t, ok)

	set.tallied("subsonic:1", kindPlaylists, 11)

	count, counted := set.playlistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	_, counted = set.total("subsonic:1")
	assert.False(t, counted, "a count of playlists is no count of albums")

	set.noted("subsonic:1", errors.New("fake: refused"))
	assert.Equal(t, StatusOffline, set.list[2].Status)

	set.noted("subsonic:1", context.Canceled)
	assert.Equal(t, StatusOffline, set.list[2].Status, "a canceled call says nothing")

	set.refreshKey("subsonic:1")
	set.refreshKey(boardYouTubeKey)
	set.refreshKey("gone:1")
	assert.Equal(t, 1, server.refreshed, "only the source asked for drops what it keeps")

	assert.Equal(t, []sources.ListQuery(nil), server.pages, "nothing was listed")
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// refreshingPlaylists is a server's browser that keeps its answers, as the listing cache does. It
// counts how often it drops them.
type refreshingPlaylists struct {
	*fakePlaylists

	// refreshed counts the calls to Refresh.
	refreshed int
}

// Refresh counts the call.
func (r *refreshingPlaylists) Refresh() {
	r.refreshed++
}

// TestPlaylistSourceSet covers the lineup's side of the Playlists view. Its sources come in the
// menu's order, gofi first and YouTube after the servers. The counts of playlists are kept apart
// from the counts of albums. The test also covers the status a playlist call reports and a refresh
// of one source's cache.
func TestPlaylistSourceSet(t *testing.T) {
	t.Parallel()

	server := &refreshingPlaylists{fakePlaylists: newFakePlaylists()}
	files := source.Connection{Browser: listingBrowser(source.LocalKey, 0, 0), Key: source.LocalKey, Name: localName}
	set := newLineup(t.Context(), []source.Connection{
		files, youtubeLister(newFakePlaylists()),
		withCapabilities(source.Connection{Browser: server, Lists: server, Key: "subsonic:1", Name: "Zeta"}),
	})

	assert.NotEqual(t, source.PlaylistsKey, set.playlistSources()[0].Key, "no gofi without its library")

	set.own = ownSource(ownLists(&modelOptions{Playlists: ownTestLibrary(t)}))

	keys := make([]string, 0, len(set.list)+1)
	for _, src := range set.playlistSources() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.PlaylistsKey, "subsonic:1", boardYouTubeKey}, keys, "the local files keep no playlists")

	set.tallied("subsonic:1", kindPlaylists, 11)

	count, counted := set.playlistTotal("subsonic:1")
	assert.True(t, counted)
	assert.Equal(t, 11, count)

	_, counted = set.total("subsonic:1")
	assert.False(t, counted, "a count of playlists is no count of albums")

	set.noted("subsonic:1", errors.New("fake: refused"))
	assert.Equal(t, source.StatusOffline, set.list[2].Status)

	set.noted("subsonic:1", context.Canceled)
	assert.Equal(t, source.StatusOffline, set.list[2].Status, "a canceled call says nothing")

	set.refreshKey("subsonic:1")
	set.refreshKey(boardYouTubeKey)
	set.refreshKey("gone:1")
	assert.Equal(t, 1, server.refreshed, "only the source asked for drops what it keeps")

	assert.Equal(t, []media.ListQuery(nil), server.pages, "nothing was listed")
}

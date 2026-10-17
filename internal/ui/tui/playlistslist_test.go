// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// TestPlaylistsView covers key 7 on a model whose one playlist source is YouTube: the Playlists
// view lists its playlists, titled and counted as Playlists, the sidebar marks YouTube and counts
// its playlists while the Albums tab keeps the local files, and a adds the videos of the playlist
// under the cursor, each naming the playlist as where it was queued from. ctrl+r lists the playlists again, and
// the Albums view still lists the local files, which [ and ] do not leave for YouTube.
func TestPlaylistsView(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	ctrl.EXPECT().Add(mock.Anything, playlistQueue(lister.videos, playback.Origin{Source: lister.playlists[1].Source, Ref: lister.playlists[1].Ref})).Return(nil).Once()

	pressAndLoad(t, m, tabPress(tabPlaylists))

	assert.Equal(t, tabPlaylists, m.view.tab)
	assert.Empty(t, lister.queries, "the Playlists view asks for no albums")
	assert.Equal(t, []sources.ListQuery{{Offset: 0, Limit: paging.DefaultPageSize}}, lister.pages)

	frame := plainFrame(m)
	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Playlists")
	assert.Contains(t, rows[fullTop], "╭─ Playlists 3 ──  ≡ List  ▦ Grid  ─", "the toolbar keeps the place the Albums title gives it")
	assert.Contains(t, rows[fullTop], "source YouTube ▾ · sort Recently added ▾")
	assert.Contains(t, rows[fullTop+1], "Videos     Length")
	assert.Contains(t, frame, "Late Night Trip Hop")
	assert.Contains(t, frame, "1,287   96:14:37")
	assert.True(t, strings.HasPrefix(rows[fullTop+4], "│▎ ◇ Playlists       4 │"))
	assert.True(t, strings.HasPrefix(rows[fullTop+9], "│  ● Local"), "the Albums tab's source is not marked")
	assert.True(t, strings.HasPrefix(rows[fullTop+10], "│▎ ● YouTube"), "the sidebar marks the view's source")
	assert.Contains(t, rows[fullTop+10], "         3 │", "the sidebar counts the playlists")

	src, _ := m.lineup.active()
	assert.Equal(t, sources.LocalKey, src.Key, "the active source stays the local files")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('a'))
	assert.Equal(t, []string{lister.playlists[1].Ref}, lister.lists, "a loads the playlist under the cursor")

	pressAndLoad(t, m, ctrlKey('r'))
	assert.Len(t, lister.pages, 2, "a refresh lists the playlists again")
	assert.Equal(t, 0, m.view.lists.shelf.albumList.Cursor, "from the first playlist")

	pressAndLoad(t, m, keyRune('2'))
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Albums 1,046 ─")
	assert.True(t, strings.HasPrefix(splitFrame(m)[fullTop+9], "│▎ ● Local"))

	pressAndLoad(t, m, keyRune(']'))
	src, _ = m.lineup.active()
	assert.Equal(t, sources.LocalKey, src.Key, "] passes over YouTube, which lists no albums")
}

// TestPlaylistsEmptyAndFailed covers a source with no playlists, which reads No playlists yet,
// a listing that fails, which reads the failure, and a playlist whose videos do not load, which
// a toast names.
func TestPlaylistsEmptyAndFailed(t *testing.T) {
	t.Parallel()

	empty := newFakePlaylists()
	empty.playlists = nil

	m, _ := playlistsModel(t, empty)
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, plainFrame(m), noPlaylistsCopy)
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 0 ──")

	failing := newFakePlaylists()
	failing.listErr = errPlaylists

	m, _ = playlistsModel(t, failing)
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, plainFrame(m), "× load failed · ctrl+r")
	assert.Equal(t, StatusOffline, m.lineup.list[1].Status)

	lister := newFakePlaylists()

	m, _ = playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	lister.listErr = errPlaylists

	pressAndLoad(t, m, keyRune('a'))
	assert.Contains(t, plainFrame(m), toast.PlaylistTitle)
}

// TestPlaylistSources covers the sources each source menu offers: the Playlists view's lists
// gofi first, then the servers by name, then YouTube, even where YouTube sorts among the servers
// in the sidebar, and leaves out the local files. The Albums view's leaves out YouTube and gofi,
// which list no albums. Enter in the Playlists view's menu, and [ and ], change its source alone.
func TestPlaylistSources(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModelWith(t, ownLibrary(t),
		playlistServer("subsonic:1", "Navidrome", newFakePlaylists()),
		youtubeLister(newFakePlaylists()),
		playlistServer("subsonic:2", "Zeta", newFakePlaylists()),
	)

	names := func() []string {
		all := make([]string, 0, len(m.view.menu.entries))
		for _, entry := range m.view.menu.entries {
			all = append(all, entry.name)
		}

		return all
	}

	pressAndLoad(t, m, ctrlKey('s'))
	assert.Equal(t, []string{localName, "Navidrome", "Zeta"}, names(), "the Albums menu lists the sources with albums")
	pressAndLoad(t, m, keyCode(tea.KeyEscape))

	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Equal(t, ownName, m.view.lists.shelf.source, "the view opens on gofi's own playlists")
	assert.Equal(t, -1, m.view.active, "the sidebar marks no source for gofi")

	pressAndLoad(t, m, ctrlKey('s'))
	assert.Equal(t, []string{ownName, "Navidrome", "Zeta", youtubeDisplay}, names())

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, "subsonic:1", m.view.lists.key)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, sources.PlaylistsKey, m.view.lists.key)
	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, boardYouTubeKey, m.view.lists.key, "[ wraps around to the last source")

	src, _ := m.lineup.active()
	assert.Equal(t, sources.LocalKey, src.Key, "the Albums tab's source stays")
}

// TestStalePlaylistPages covers pages that no longer belong to a listing: a page of playlists of
// an older generation of the Playlists view, or of another source, is dropped, and an album page
// never lands among playlists.
func TestStalePlaylistPages(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	_, gen := m.view.lists.generation()
	page := listingPage(designAlbums(), 0, designAlbumCount)

	assert.Nil(t, m.landPlaylists(&albumPageMsg{key: boardYouTubeKey, page: page, gen: gen - 1, playlists: true}))
	assert.Nil(t, m.landPlaylists(&albumPageMsg{key: "subsonic:9", page: page, gen: gen, playlists: true}))

	_, cmd := m.Update(albumPageMsg{key: boardYouTubeKey, page: page, gen: gen, playlists: false})
	assert.Nil(t, cmd)

	length, _ := m.view.lists.shelf.albums.Length()
	assert.Equal(t, 3, length, "the stale pages are dropped")
}

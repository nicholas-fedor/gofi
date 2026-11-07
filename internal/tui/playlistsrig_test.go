// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// TestPlaylistDetailInModel covers enter on a playlist, which opens its detail and loads its videos
// through PlaylistTracks. Enter there plays the playlist from the video under the cursor. Esc goes
// back to the playlists.
func TestPlaylistDetailInModel(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)
	items := playlistItems(lister.videos, catalog.Origin{Source: boardYouTubeKey, Ref: playliststest.LikedRef})

	ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.True(t, m.view.lists.Detailed())
	assert.False(t, detailShows(&m.view), "the Albums tab's detail stays closed")
	assert.Equal(t, []string{playliststest.LikedRef}, lister.lists)
	assert.Empty(t, lister.refs, "the detail asks for the playlist's videos, not an album's tracks")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Playlists › Liked Music")
	assert.Contains(t, plainFrame(m), "20 videos  ·  27 h 48 min")
	assert.Contains(t, plainFrame(m), "Channel")
	assert.Contains(t, plainFrame(m), "1–15 of 20")

	pressAndLoad(t, m, keyRune('j'))
	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)))

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.lists.Detailed())
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 3 ")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.False(t, m.view.lists.Detailed(), "the Playlists key goes back to the list")
}

// TestServerPlaylistDetail covers a server's playlist. Its count column reads Tracks. Its detail
// counts tracks and names their artists, where a YouTube playlist's counts videos and names their
// channels.
func TestServerPlaylistDetail(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	for i := range lister.playlists {
		lister.playlists[i].Source = designtest.ServerKey
	}

	for i := range lister.videos {
		lister.videos[i].Source = designtest.ServerKey
	}

	m, _ := playlistsModelWith(t, nil, playlistServer(designtest.ServerKey, boardServerName, lister))

	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, splitFrame(m)[fullTop+1], "Tracks     Length")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	frame := plainFrame(m)
	assert.Contains(t, frame, "20 tracks  ·  27 h 48 min")
	assert.Contains(t, frame, "Artist")
	assert.NotContains(t, frame, "Channel")
}

// TestPlaylistsView covers key 7 on a model whose one playlist source is YouTube. The Playlists
// view lists its playlists, titled and counted as Playlists. The sidebar marks YouTube and counts
// its playlists, while the Albums tab keeps the local files. a adds the videos of the playlist
// under the cursor, each naming the playlist as where it was queued from. ctrl+r lists the
// playlists again. The Albums view still lists the local files, which [ and ] do not leave for
// YouTube.
func TestPlaylistsView(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, ctrl := playlistsModel(t, lister)

	ctrl.EXPECT().Add(mock.Anything, playlistItems(lister.videos, catalog.Origin{Source: lister.playlists[1].Source, Ref: lister.playlists[1].Ref})).Return(nil).Once()

	pressAndLoad(t, m, tabPress(tabPlaylists))

	assert.Equal(t, tabPlaylists, m.view.tab)
	assert.Empty(t, lister.queries, "the Playlists view asks for no albums")
	assert.Equal(t, []catalog.ListQuery{{Offset: 0, Limit: paging.DefaultPageSize}}, lister.pages)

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

	src, _ := m.lineup.Active()
	assert.Equal(t, source.LocalKey, src.Key, "the active source stays the local files")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('a'))
	assert.Equal(t, []string{lister.playlists[1].Ref}, lister.lists, "a loads the playlist under the cursor")

	pressAndLoad(t, m, ctrlKey('r'))
	assert.Len(t, lister.pages, 2, "a refresh lists the playlists again")
	assert.Equal(t, 0, m.view.lists.Cursor(), "from the first playlist")

	pressAndLoad(t, m, keyRune('2'))
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Albums 1,046 ─")
	assert.True(t, strings.HasPrefix(splitFrame(m)[fullTop+9], "│▎ ● Local"))

	pressAndLoad(t, m, keyRune(']'))
	src, _ = m.lineup.Active()
	assert.Equal(t, source.LocalKey, src.Key, "] passes over YouTube, which lists no albums")
}

// TestPlaylistsEmptyAndFailed covers a source with no playlists, which reads No playlists yet. It
// covers a listing that fails, which reads the failure. It also covers a playlist whose videos do
// not load, which a toast names.
func TestPlaylistsEmptyAndFailed(t *testing.T) {
	t.Parallel()

	empty := newFakePlaylists()
	empty.playlists = nil

	m, _ := playlistsModel(t, empty)
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, plainFrame(m), "No playlists yet")
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 0 ──")

	failing := newFakePlaylists()
	failing.listErr = errPlaylists

	m, _ = playlistsModel(t, failing)
	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Contains(t, plainFrame(m), "× load failed · ctrl+r")
	assert.Equal(t, source.StatusOffline, m.lineup.All()[1].Status)

	lister := newFakePlaylists()

	m, _ = playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	lister.listErr = errPlaylists

	pressAndLoad(t, m, keyRune('a'))
	assert.Contains(t, plainFrame(m), toast.PlaylistTitle)
}

// TestPlaylistSources covers the sources each source menu offers. The Playlists view's menu lists
// gofi first, then the servers by name, then YouTube. YouTube comes last even where it sorts among
// the servers in the sidebar. The menu leaves out the local files. The Albums view's menu leaves
// out YouTube and gofi, which list no albums. Enter in the Playlists view's menu changes its source
// alone, and so do [ and ].
func TestPlaylistSources(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModelWith(t, ownTestLibrary(t),
		playlistServer("subsonic:1", "Navidrome", newFakePlaylists()),
		youtubeLister(newFakePlaylists()),
		playlistServer("subsonic:2", "Zeta", newFakePlaylists()),
	)

	names := func() []string {
		listed := m.playlistSources()
		all := make([]string, 0, len(listed))

		for i := range listed {
			all = append(all, listed[i].Name)
		}

		return all
	}

	albums := make([]string, 0, 3)
	for _, choice := range m.runtime(tabAlbums).Lineup.Choices() {
		albums = append(albums, choice.Name)
	}

	assert.Equal(t, []string{localName, "Navidrome", "Zeta"}, albums, "the Albums menu lists the sources with albums")

	pressAndLoad(t, m, tabPress(tabPlaylists))
	assert.Equal(t, source.PlaylistsKey, m.view.lists.SourceName(), "the view opens on gofi's own playlists")
	assert.Equal(t, -1, m.view.active, "the sidebar marks no source for gofi")

	pressAndLoad(t, m, ctrlKey('s'))
	require.True(t, m.view.lists.Menu())
	assert.Equal(t, []string{source.PlaylistsKey, "Navidrome", "Zeta", youtubekind.Name}, names())

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, "subsonic:1", m.view.lists.SourceKey())

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, source.PlaylistsKey, m.view.lists.SourceKey())
	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, boardYouTubeKey, m.view.lists.SourceKey(), "[ wraps around to the last source")

	src, _ := m.lineup.Active()
	assert.Equal(t, source.LocalKey, src.Key, "the Albums tab's source stays")
}

// ownModel builds the playlists tests' model with gofi's own playlists and opens the Playlists view
// on them. One of the playlists, named Late Night, holds the entries of the tests' gofi playlist:
// a local track, one whose server is gone, one whose file is missing, and another local track.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *playlists.Library: gofi's own playlists.
func ownModel(t *testing.T) (*Model, *mocks.MockControls, *playlists.Library) {
	t.Helper()

	lib := ownTestLibrary(t)

	_, err := lib.Create(t.Context(), "Late Night")
	require.NoError(t, err)

	_, err = lib.Add(t.Context(), "Late Night", ownEntries())
	require.NoError(t, err)

	m, ctrl := playlistsModelWith(t, lib)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	return m, ctrl, lib
}

// queuedEntries returns the entries of the tests' gofi playlist as gofi's own playlist with an ID
// queues them: each names the playlist as where it was queued from.
func queuedEntries(id int64) []queue.Item {
	items := ownEntries()
	for i := range items {
		items[i].From = playlists.Origin(id)
	}

	return items
}

// TestOwnPlaylists covers gofi's own playlists in the Playlists view. Their source picker reads
// gofi. The table counts tracks and owns them by gofi. The detail lists every entry with its
// source, and the entries that cannot play are dim and name why.
func TestOwnPlaylists(t *testing.T) {
	t.Parallel()

	m, _, _ := ownModel(t)
	rows := splitFrame(m)

	assert.Contains(t, rows[fullTop], "╭─ Playlists 1 ──")
	assert.Contains(t, rows[fullTop], "source gofi ▾")
	assert.Contains(t, rows[fullTop+1], "Tracks     Length")
	assert.Contains(t, rows[fullTop+3], "Late Night")
	assert.Contains(t, rows[fullTop+3], "gofi")

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())
	require.Len(t, slices.Collect(m.view.lists.Tracks()), 4)

	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)
	rows = strings.Split(frame.Plain(), "\n")

	// origin returns the row that shows a title, and the row's place.
	origin := func(title string) (string, int) {
		at := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, title) })
		require.GreaterOrEqual(t, at, 0, title)

		return rows[at], at
	}

	angel, _ := origin("Angel")
	gone, goneAt := origin("Risingson")
	missing, _ := origin("Teardrop")

	assert.Contains(t, angel, localName)
	assert.Contains(t, gone, "source removed")
	assert.Contains(t, missing, "missing")
	assert.Contains(t, rows[0], "gofi › Playlists › Late Night")
	assert.Contains(t, frame.Plain(), "4 tracks")
	assert.Contains(t, frame.Plain(), "Source")

	col := len([]rune(gone[:strings.Index(gone, "Risingson")]))
	assert.Equal(t, m.palette.Dim.FG, frame.StyleAt(col, goneAt).FG, "an entry that cannot play is dim")
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail. Enter plays the
// entries that can still play, from the one under the cursor or from the first after it that can. a
// adds an entry that can play and does not add one that cannot.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := ownModel(t)
	entries := queuedEntries(1)
	playable := []queue.Item{entries[0], entries[3]}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once()
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	pressAndLoad(t, m, keyRune('j'))
	ctrl.EXPECT().Play(mock.Anything, playable, 1).Return(nil).Once()
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.Nil(t, press(t, m, keyRune('a')), "an entry whose source is gone is not added")

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('j'))
	ctrl.EXPECT().Add(mock.Anything, playable[1:]).Return(nil).Once()
	pressAndLoad(t, m, keyRune('a'))
}

// TestOwnPlaylistAdd covers a and A on the Playlists view's list of gofi's own playlists, which
// queue the entries that can still play, each with its own album and naming the playlist as where
// it was queued from.
func TestOwnPlaylistAdd(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := ownModel(t)
	entries := queuedEntries(1)

	ctrl.EXPECT().Add(mock.Anything, []queue.Item{entries[0], entries[3]}).Return(nil).Once()
	pressAndLoad(t, m, keyRune('a'))
}

// TestPlaylistsChanged covers a command changing gofi's own playlists while the Playlists view
// lists them. A new playlist shows. A renamed one renames the open detail and its breadcrumb. A
// deleted one closes it. The message changes nothing while the view lists another source.
func TestPlaylistsChanged(t *testing.T) {
	t.Parallel()

	m, _, lib := ownModel(t)

	_, err := lib.Create(t.Context(), "Kitchen Disco")
	require.NoError(t, err)

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyRune('j'))
	drain(t, m, send(m, panel.ChangedMsg{Kind: changes.KindPlaylists}))
	assert.Contains(t, plainFrame(m), "Late Night", "the detail stays open")
	assert.Equal(t, "Risingson", focusedTrack(t, m).Title, "the detail keeps its cursor")

	renamed, err := lib.Rename(t.Context(), "Late Night", "Late Late Night")
	require.NoError(t, err)

	drain(t, m, send(m, panel.ChangedMsg{Kind: changes.KindPlaylists}))
	assert.Contains(t, splitFrame(m)[0], "gofi › Playlists › Late Late Night")

	_, err = lib.Delete(t.Context(), renamed.ID, renamed.Count)
	require.NoError(t, err)

	drain(t, m, send(m, panel.ChangedMsg{Kind: changes.KindPlaylists}))
	assert.False(t, m.view.lists.Detailed(), "the deleted playlist's detail closes")
	assert.Contains(t, splitFrame(m)[fullTop], "╭─ Playlists 1 ──")
	assert.Contains(t, plainFrame(m), "Kitchen Disco")

	other, _ := playlistsModel(t, newFakePlaylists())
	pressAndLoad(t, other, tabPress(tabPlaylists))
	assert.Nil(t, other.view.lists.Changed(), "another source lists nothing again")
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists_test

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestPlaylistDetailInModel covers enter on a playlist, which opens its detail and loads its videos
// through PlaylistTracks.
//
// The Albums view, which keeps the local files, opens no album's detail on that enter, so the
// local files are asked for no album's tracks. Enter in the detail plays the playlist from the
// video under the cursor. Esc goes back to the playlists.
func TestPlaylistDetailInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		files := boardFiles()
		r := playlistsRigWith(t, files, nil, youtubeSource(lister))
		items := playlistItems(lister.lists.Tracks, catalog.Origin{Source: accountstest.YouTubeKey, Ref: playliststest.LikedRef})

		r.Ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once()

		r.Press(panelview.TabPlaylists.Key(), keymap.Enter)

		require.True(t, detailed(r))
		assert.Empty(t, files.Refs, "the Albums view opens no album's detail")
		assert.Equal(t, []string{playliststest.LikedRef}, lister.lists.Asked)
		assert.Empty(t, lister.albums.Refs, "the detail asks for the playlist's videos, not an album's tracks")

		rows := r.Lines()
		assert.Contains(t, rows[0], "gofi › Playlists › Liked Music")
		assert.Contains(t, r.Frame(), "20 videos  ·  27 h 48 min")
		assert.Contains(t, r.Frame(), "Channel")
		assert.Contains(t, r.Frame(), "1–15 of 20")

		r.Press(keymap.ListDown)
		assert.Nil(t, r.Pressed(keymap.Enter))

		r.Press(keymap.Esc)
		assert.False(t, detailed(r))
		assert.Contains(t, r.Lines()[fullTop], "╭─ Playlists 3 ")

		r.Press(keymap.Enter, panelview.TabPlaylists.Key())
		assert.False(t, detailed(r), "the Playlists key goes back to the list")
	})
}

// TestServerPlaylistDetail covers a server's playlist.
//
// Its count column reads Tracks. Its detail counts tracks and names their artists, where a YouTube
// playlist's counts videos and names their channels.
func TestServerPlaylistDetail(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		for i := range lister.lists.Listing {
			lister.lists.Listing[i].Source = designtest.ServerKey
		}

		for i := range lister.lists.Tracks {
			lister.lists.Tracks[i].Source = designtest.ServerKey
		}

		r := playlistsRigWith(t, boardFiles(), nil, serverSource(designtest.ServerKey, "Navidrome", lister))

		r.Press(panelview.TabPlaylists.Key())
		assert.Contains(t, r.Lines()[fullTop+1], "Tracks     Length")

		r.Press(keymap.Enter)

		shown := r.Frame()
		assert.Contains(t, shown, "20 tracks  ·  27 h 48 min")
		assert.Contains(t, shown, "Artist")
		assert.NotContains(t, shown, "Channel")
	})
}

// TestPlaylistsView covers the Playlists key on a TUI whose one playlist source is YouTube.
//
// The Playlists view lists its playlists, titled and counted as Playlists. The sidebar marks
// YouTube and counts its playlists, while the Albums tab keeps the local files. a adds the videos
// of the playlist under the cursor, each naming the playlist as where it was queued from. ctrl+r
// lists the playlists again. The Albums view still lists the local files, which ] and [ do not
// leave for YouTube.
func TestPlaylistsView(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := newFakeLister()
		r := playlistsRig(t, lister)
		second := lister.lists.Listing[1]

		r.Ctrl.EXPECT().Add(mock.Anything, playlistItems(lister.lists.Tracks, catalog.Origin{Source: second.Source, Ref: second.Ref})).
			Return(nil).Once()

		r.Press(panelview.TabPlaylists.Key())

		assert.Empty(t, lister.albums.Queries, "the Playlists view asks for no albums")
		assert.Equal(t, []catalog.PlaylistQuery{{Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.PlaylistSourceOrder}}, lister.lists.Pages)

		shown := r.Frame()
		rows := r.Lines()
		assert.Contains(t, rows[0], "gofi › Playlists")
		assert.Contains(t, rows[fullTop], "╭─ Playlists 3 ──  ≡ List  ▦ Grid  ─", "the toolbar keeps the place the Albums title gives it")
		assert.Contains(t, rows[fullTop], "source YouTube ▾ · sort Source order ▾")
		assert.Contains(t, rows[fullTop+1], "Videos     Length")
		assert.Contains(t, shown, "Late Night Trip Hop")
		assert.Contains(t, shown, "1,287   96:14:37")
		assert.True(t, strings.HasPrefix(rows[fullTop+4], "│▎ ◇ Playlists       4 │"), "the sidebar marks the Playlists tab")
		assert.True(t, strings.HasPrefix(rows[fullTop+9], "│  ● Local"), "the Albums tab's source is not marked")
		assert.True(t, strings.HasPrefix(rows[fullTop+10], "│▎ ● YouTube"), "the sidebar marks the view's source")
		assert.Contains(t, rows[fullTop+10], "         3 │", "the sidebar counts the playlists")

		r.Press(keymap.ListDown, keymap.Add)
		assert.Equal(t, []string{second.Ref}, lister.lists.Asked, "a loads the playlist under the cursor")

		r.Press(keymap.Refresh)
		assert.Len(t, lister.lists.Pages, 2, "a refresh lists the playlists again")
		assert.Equal(t, []string{"Liked Music"}, selected(t, r, playlistTitles(lister)...), "from the first playlist")

		r.Press(panelview.TabAlbums.Key())
		assert.Contains(t, r.Lines()[fullTop], "╭─ Albums 1,046 ─")
		assert.True(t, strings.HasPrefix(r.Lines()[fullTop+9], "│▎ ● Local"), "the active source stays the local files")

		r.Press(keymap.NextSource)
		assert.Contains(t, r.Lines()[fullTop], "╭─ Albums 1,046 ─", "] passes over YouTube, which lists no albums")
		assert.True(t, strings.HasPrefix(r.Lines()[fullTop+9], "│▎ ● Local"), "] passes over YouTube, which lists no albums")

		r.Press(keymap.PrevSource)
		assert.Contains(t, r.Lines()[fullTop], "╭─ Albums 1,046 ─", "[ passes over YouTube, which lists no albums")
		assert.True(t, strings.HasPrefix(r.Lines()[fullTop+9], "│▎ ● Local"), "[ passes over YouTube, which lists no albums")
	})
}

// TestPlaylistsEmptyAndFailed covers a source with no playlists, which reads No playlists yet.
//
// It covers a listing that fails, which reads the failure and marks the source offline. It also
// covers a playlist whose videos do not load, which a toast names.
func TestPlaylistsEmptyAndFailed(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		empty := newFakeLister()
		empty.lists.Listing = nil

		r := playlistsRig(t, empty)
		r.Press(panelview.TabPlaylists.Key())
		assert.Contains(t, r.Frame(), "No playlists yet")
		assert.Contains(t, r.Lines()[fullTop], "╭─ Playlists 0 ──")

		failing := newFakeLister()
		failing.lists.Err = errPlaylists

		r = playlistsRig(t, failing)
		r.Press(panelview.TabPlaylists.Key())
		assert.Contains(t, r.Frame(), "× load failed · ctrl+r")

		_, youtube := r.Cell("│▎ " + style.GlyphFailed + " YouTube")
		assert.Contains(t, r.Lines()[youtube], sourcecard.OfflineCopy+" │", "the sidebar marks the source offline")

		lister := newFakeLister()

		r = playlistsRig(t, lister)
		r.Press(panelview.TabPlaylists.Key())

		lister.lists.Err = errPlaylists

		r.Press(keymap.Add)
		assert.Contains(t, r.Frame(), ask.PlaylistTitle)
	})
}

// TestPlaylistSources covers the sources each source menu offers.
//
// The Playlists view's menu lists gofi first, then the servers by name, then YouTube. YouTube comes
// last even where it sorts among the servers in the sidebar. The menu leaves out the local files.
// The Albums view's menu leaves out YouTube and gofi, which list no albums. Enter in the Playlists
// view's menu changes its source alone, and so do [ and ], which wrap around the ends.
func TestPlaylistSources(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := playlistsRigWith(t, boardFiles(), ownLibrary(t),
			serverSource("subsonic:1", "Navidrome", newFakeLister()),
			youtubeSource(newFakeLister()),
			serverSource("subsonic:2", "Zeta", newFakeLister()),
		)

		r.Press(keymap.SourceMenu)
		assert.Equal(t, []string{localName, "Navidrome", "Zeta"}, menuNames(t, r), "the Albums menu lists the sources with albums")
		r.Press(keymap.Esc)

		r.Press(panelview.TabPlaylists.Key())
		assert.Contains(t, r.Lines()[fullTop], "source "+source.PlaylistsKey+" ▾", "the view opens on gofi's own playlists")
		assert.Empty(t, markedSources(r), "the sidebar marks no source for gofi")

		r.Press(keymap.SourceMenu)
		assert.Equal(t, []string{source.PlaylistsKey, "Navidrome", "Zeta", "YouTube"}, menuNames(t, r))

		r.Press(keymap.ListDown, keymap.Enter)
		assert.Contains(t, r.Lines()[fullTop], "source Navidrome ▾")

		r.Press(keymap.PrevSource)
		assert.Contains(t, r.Lines()[fullTop], "source "+source.PlaylistsKey+" ▾")
		r.Press(keymap.PrevSource)
		assert.Contains(t, r.Lines()[fullTop], "source YouTube ▾", "[ wraps around to the last source")
		r.Press(keymap.NextSource)
		assert.Contains(t, r.Lines()[fullTop], "source "+source.PlaylistsKey+" ▾", "] wraps around to the first source")
		r.Press(keymap.NextSource)
		assert.Contains(t, r.Lines()[fullTop], "source Navidrome ▾")

		r.Press(panelview.TabAlbums.Key())
		assert.True(t, strings.HasPrefix(r.Lines()[fullTop+11], "│▎ ● Local"), "the Albums tab's source stays")
	})
}

// ownModel builds the playlists tests' rig with gofi's own playlists and opens the Playlists view
// on them.
//
// One of the playlists, named Late Night, holds the entries of the tests' gofi playlist: a local
// track, one whose server is gone, one whose file is missing, and another local track. It is called
// inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *playlists.Library: gofi's own playlists.
func ownModel(t *testing.T) (*rig.Rig, *playlists.Library) {
	t.Helper()

	lib := ownLibrary(t)

	_, err := lib.Create(t.Context(), "Late Night")
	require.NoError(t, err)

	_, err = lib.Add(t.Context(), "Late Night", ownEntries())
	require.NoError(t, err)

	r := playlistsRigWith(t, boardFiles(), lib)
	r.Press(panelview.TabPlaylists.Key())

	return r, lib
}

// queuedEntries returns the entries of the tests' gofi playlist as gofi's own playlist with an ID
// queues them.
//
// Each entry has the playlist as where it was queued from.
//
// Parameters:
//   - id: the playlist's ID.
//
// Returns:
//   - []queue.Item: the entries' items.
func queuedEntries(id int64) []queue.Item {
	items := ownEntries()
	for i := range items {
		items[i].From = playlists.Origin(id)
	}

	return items
}

// TestOwnPlaylists covers gofi's own playlists in the Playlists view.
//
// Their source picker reads gofi. The table counts tracks and owns them by gofi. The detail lists
// every entry with its source, and the entries that cannot play are dim and name why.
func TestOwnPlaylists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := ownModel(t)
		rows := r.Lines()

		assert.Contains(t, rows[fullTop], "╭─ Playlists 1 ──")
		assert.Contains(t, rows[fullTop], "source gofi ▾")
		assert.Contains(t, rows[fullTop+1], "Tracks     Length")
		assert.Contains(t, rows[fullTop+3], "Late Night")
		assert.Contains(t, rows[fullTop+3], "gofi")

		r.Press(keymap.Enter)
		require.True(t, detailed(r))

		rows = r.Lines()

		_, angel := r.Cell("Angel")
		goneCol, gone := r.Cell("Risingson")
		_, missing := r.Cell("Teardrop")
		_, _ = r.Cell("Dissolved Girl")

		assert.Contains(t, rows[angel], localName)
		assert.Contains(t, rows[gone], "source removed")
		assert.Contains(t, rows[missing], "missing")
		assert.Contains(t, rows[0], "gofi › Playlists › Late Night")
		assert.Contains(t, r.Frame(), "4 tracks")
		assert.Contains(t, r.Frame(), "Source")

		pal := designtest.Palette(t)
		assert.True(t, drawnIn(t, r, goneCol, gone, pal.Dim.FG), "an entry that cannot play is dim")
	})
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail.
//
// Enter plays the entries that can still play, from the one under the cursor or from the first
// after it that can. a adds an entry that can play and does not add one that cannot.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := ownModel(t)
		entries := queuedEntries(1)
		playable := []queue.Item{entries[0], entries[3]}

		r.Press(keymap.Enter)

		r.Ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once()
		r.Press(keymap.Enter)

		r.Press(keymap.ListDown)
		r.Ctrl.EXPECT().Play(mock.Anything, playable, 1).Return(nil).Once()
		r.Press(keymap.Enter)

		assert.Nil(t, r.Pressed(keymap.Add), "an entry whose source is gone is not added")

		r.Press(keymap.ListDown, keymap.ListDown)
		r.Ctrl.EXPECT().Add(mock.Anything, playable[1:]).Return(nil).Once()
		r.Press(keymap.Add)
	})
}

// TestOwnPlaylistAdd covers a on the Playlists view's list of gofi's own playlists.
//
// It queues the entries that can still play. Each has the album of its track, and the playlist as
// where it was queued from.
func TestOwnPlaylistAdd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := ownModel(t)
		entries := queuedEntries(1)

		r.Ctrl.EXPECT().Add(mock.Anything, []queue.Item{entries[0], entries[3]}).Return(nil).Once()
		r.Press(keymap.Add)
	})
}

// TestOwnPlaylistContext covers the context menu of one of gofi's own playlists.
//
// A right click on Late Night opens its menu with Rename… and Delete…. Play plays the entries that
// can still play from the first, and Shuffle turns shuffle on first.
func TestOwnPlaylistContext(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := ownModel(t)
		entries := queuedEntries(1)
		playable := []queue.Item{entries[0], entries[3]}

		col, row := r.Cell("Late Night")
		r.RightClick(col, row)

		frame := r.Frame()
		require.Contains(t, frame, "─ Late Night ─")
		assert.Contains(t, frame, "│ Rename…           e │")
		assert.Contains(t, frame, "│ Delete…           x │")

		// Play and Shuffle are the second and third entries, below the title and Open.
		top := r.Lines()[row+1]
		box := len([]rune(top[:strings.Index(top, "╭")]))

		r.Ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once()
		r.Click(box+layout.Margin, row+3)

		r.RightClick(col, row)
		r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
		r.Ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once()
		r.Click(box+layout.Margin, row+4)
	})
}

// TestPlaylistsChanged covers a command changing gofi's own playlists while the Playlists view
// lists them.
//
// A new playlist shows. A renamed one renames the open detail and its breadcrumb. A deleted one
// closes it. The message changes nothing while the view lists another source.
func TestPlaylistsChanged(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, lib := ownModel(t)

		_, err := lib.Create(t.Context(), "Kitchen Disco")
		require.NoError(t, err)

		r.Press(keymap.Enter, keymap.ListDown)
		r.Send(ask.ChangedMsg{Kind: changes.KindPlaylists})
		assert.True(t, detailed(r), "the detail stays open")
		assert.Equal(t, []string{"Risingson"}, selected(t, r, entryTitles()...), "the detail keeps its cursor")

		renamed, err := lib.Rename(t.Context(), "Late Night", "Late Late Night")
		require.NoError(t, err)

		r.Send(ask.ChangedMsg{Kind: changes.KindPlaylists})
		assert.Contains(t, r.Lines()[0], "gofi › Playlists › Late Late Night")

		_, err = lib.Delete(t.Context(), renamed.ID, renamed.Count)
		require.NoError(t, err)

		r.Send(ask.ChangedMsg{Kind: changes.KindPlaylists})
		assert.False(t, detailed(r), "the deleted playlist's detail closes")
		assert.Contains(t, r.Lines()[fullTop], "╭─ Playlists 1 ──")
		assert.Contains(t, r.Frame(), "Kitchen Disco")

		lister := newFakeLister()
		other := playlistsRig(t, lister)
		other.Press(panelview.TabPlaylists.Key())
		other.Send(ask.ChangedMsg{Kind: changes.KindPlaylists})
		assert.Len(t, lister.lists.Pages, 1, "another source lists nothing again")
	})
}

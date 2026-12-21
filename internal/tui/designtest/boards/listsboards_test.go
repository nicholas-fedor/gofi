// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"os"
	"slices"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	ownlists "github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// listsBoards returns how the rig builds the Playlists boards of the YouTube, Navidrome, and
// SoundCloud sources.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func listsBoards(board string) (boardBuild, bool) {
	switch board {
	case "playlists-120x36", "playlists-120x36-loading":
		return youtubeListsBoard(), true
	case "playlists-120x36-source-menu":
		// The menu opens on YouTube over Late Night Trip Hop, the third playlist.
		return youtubeListsBoard(keymap.Down, keymap.Down, keymap.SourceMenu), true
	case "playlists-120x36-sort-menu-source-order":
		// The menu offers the orders of a Google account's playlists, YouTube's own first.
		return youtubeListsBoard(keymap.SortMenu), true
	case "playlist-detail-120x36":
		// The board highlights Man Next Door, the seventh video.
		return youtubeListsBoard(append([]string{keymap.Enter}, slices.Repeat([]string{keymap.Down}, 6)...)...), true
	case "playlists-120x36-navidrome":
		// The board highlights Sunday Morning, the third playlist.
		return listsBoard(playlistsSources, []string{"YouTube", boardServerName}, keymap.Down, keymap.Down), true
	case "playlists-120x36-plex":
		// The board highlights Sunday Morning, the third playlist.
		return listsBoard(plexListsSources, []string{"YouTube", boardServerName, "Plex"}, keymap.Down, keymap.Down),
			true
	case "playlist-detail-120x36-read-only":
		// The detail opens on Road Trip 2026, the fifth playlist, and highlights Man Next Door, the
		// seventh track.
		keys := append(slices.Repeat([]string{keymap.Down}, 4), keymap.Enter)
		keys = append(keys, slices.Repeat([]string{keymap.Down}, 6)...)

		return listsBoard(playlistsSources, []string{"YouTube", boardServerName}, keys...), true
	case "playlist-detail-120x36-navidrome":
		// The detail opens on Trip Hop Essentials, the first playlist, and highlights Man Next Door,
		// the seventh track.
		return listsBoard(playlistsSources, []string{"YouTube", boardServerName},
			append([]string{keymap.Enter}, slices.Repeat([]string{keymap.Down}, 6)...)...), true
	case "playlist-detail-120x36-add-to-playlist":
		return serverAddToBoard, true
	case "playlists-120x36-soundcloud":
		// The board highlights Late Night Drive, the third playlist.
		return listsBoard(soundcloudListsSources, []string{"SoundCloud", boardServerName, "SoundCloud"}, keymap.Down,
			keymap.Down), true
	case "playlists-80x24":
		return youtubeListsBoard(keymap.Down, keymap.Down), true
	default:
		return nil, false
	}
}

// youtubeListsBoard returns the build of a board of the YouTube source's playlists, listed after
// Navidrome's, after which the keys are pressed.
//
// Parameters:
//   - keys: the keys.
//
// Returns:
//   - boardBuild: the build.
func youtubeListsBoard(keys ...string) boardBuild {
	return listsBoard(playlistsSources, []string{"YouTube", boardServerName, "YouTube"}, keys...)
}

// listsBoard returns the build of a board of a source's playlists.
//
// The Playlists view lists each source by its name, one after the other, and the board shows the
// last, on which the keys are pressed.
//
// Parameters:
//   - srcs: returns the sources the TUI lists.
//   - names: the sources' names, the first one that keeps playlists alone.
//   - keys: the keys.
//
// Returns:
//   - boardBuild: the build.
func listsBoard(srcs func() []source.Connection, names []string, keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := openBoard(t, board, width, height, listsConfig(t, srcs()))
		countServer(r)
		pickListed(r, width, height, names...)
		r.Press(keys...)

		return r
	}
}

// serverAddToBoard builds the board of Trip Hop Essentials on Navidrome with the Add to playlist
// menu open on Man Next Door, the seventh track. gofi keeps its four playlists of the boards.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func serverAddToBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	cfg := listsConfig(t, playlistsSources())
	keepOwnPlaylists(t, cfg)

	r := openBoard(t, board, width, height, cfg)
	countServer(r)
	pickListed(r, width, height, "YouTube", boardServerName)
	r.Press(keymap.Enter)
	r.Press(slices.Repeat([]string{keymap.Down}, 6)...)
	r.Press(keymap.AddTo)

	return r
}

// listsConfig returns the design config with gofi's own playlists and plays, kept in the session's
// store.
//
// Parameters:
//   - t: the test of the bubble.
//   - srcs: the sources the TUI lists.
//
// Returns:
//   - *rig.Config: the config.
func listsConfig(t *testing.T, srcs []source.Connection) *rig.Config {
	t.Helper()

	cfg := designConfig(t, srcs)
	cfg.Playlists, cfg.History = ownlists.NewLibrary(cfg.Session.Store, queuetest.Empty, availability.New(cfg.Session.Store, os.Stat)), history.NewLog(cfg.Session.Store)

	return cfg
}

// playlistsSources returns the design boards' sources with Navidrome keeping its 11 playlists.
//
// A connected YouTube source after them keeps its 14, and lists them in the orders of a Google
// account's.
//
// Returns:
//   - []source.Connection: the sources.
func playlistsSources() []source.Connection {
	youtube := designSource(&library.AlbumsBrowser{}, boardYouTubeKey, "YouTube", youtubeHost,
		[]catalog.AlbumSort{catalog.SortAdded}, source.StatusConnected)
	youtube.Lists, youtube.PlaylistsOnly = youtubeBoardLister(), true
	youtube.PlaylistSorts = []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks}

	return append(serverListsSources(), youtube)
}

// plexListsSources returns the design boards' sources with Plex signed in to. Navidrome and Plex
// each keep the same 11 playlists, which take changes.
//
// Returns:
//   - []source.Connection: the sources.
func plexListsSources() []source.Connection {
	srcs := playlistsSources()
	srcs[3].Status, srcs[3].PlaylistSorts = source.StatusConnected, datedSorts()
	srcs[3].Lists = &playlists.PlaylistLister{Listing: playlists.PlexPlaylistRows(boardPlexKey)}
	srcs[3].Editor = &playlists.PlaylistEditor{Err: nil, Edits: nil}

	return srcs
}

// soundcloudListsSources returns the design boards' sources with Navidrome keeping its 11
// playlists.
//
// A connected SoundCloud source after them keeps its 6, in the orders a SoundCloud account's list
// in.
//
// Returns:
//   - []source.Connection: the sources.
func soundcloudListsSources() []source.Connection {
	soundcloud := designSource(&library.AlbumsBrowser{}, boardSoundCloudKey, "SoundCloud", soundcloudHost,
		[]catalog.AlbumSort{catalog.SortAdded}, source.StatusConnected)
	soundcloud.Lists = &playlists.PlaylistLister{Listing: soundcloudPlaylistRows()}
	soundcloud.PlaylistsOnly, soundcloud.PlaylistSorts = true, datedSorts()

	return append(serverListsSources(), soundcloud)
}

// serverListsSources returns the design boards' sources with a server that keeps playlists.
//
// Navidrome keeps 11, in the orders a Subsonic server's list in, each holding Road Trip 2026's
// tracks but Trip Hop Essentials, and its playlists take changes. Jellyfin and Plex keep none.
//
// Returns:
//   - []source.Connection: the sources.
func serverListsSources() []source.Connection {
	srcs := designSources()
	srcs[1].Lists = &playlists.PlaylistLister{}
	srcs[2].Lists = &playlists.PlaylistLister{
		Listing: playlists.ServerPlaylistRows(), Tracks: playlists.RoadTripTracks(), ByRef: playlists.ServerPlaylistTracks(),
	}
	srcs[2].Editor, srcs[2].PlaylistSorts = &playlists.PlaylistEditor{Err: nil, Edits: nil}, datedSorts()
	srcs[3].Lists = &playlists.PlaylistLister{}

	return srcs
}

// datedSorts returns the orders of the sources whose playlists have their dates and counts, such as
// a Subsonic server's and a SoundCloud account's. They are the newest first, by name, the latest
// change first, and the most tracks first.
//
// Returns:
//   - []catalog.PlaylistSort: the orders.
func datedSorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{
		catalog.PlaylistAdded, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks,
	}
}

// pickListed opens the Playlists view on one source after another with a click on its row in the
// sidebar, which then counts each one's playlists.
//
// The first source keeps playlists alone, so a click on it opens the view. A window too small for
// the sidebar is made the 120x36 board's size for the clicks and then its own again.
//
// Parameters:
//   - r: the TUI.
//   - width: the window's width.
//   - height: the window's height.
//   - names: the sources' names, the one the view lists last.
func pickListed(r *rig.Rig, width, height int, names ...string) {
	if width < layout.FullMinWidth {
		r.Size(layout.FullMinWidth, 36)
	}

	for _, name := range names {
		r.Click(r.Cell("● " + name))
	}

	r.Size(width, height)
}

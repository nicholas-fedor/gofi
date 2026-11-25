// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// designView returns the TUI state each design board shows, chosen by its file name. Every board
// lists the sources of the source menu boards, with the local files active and their album orders
// offered. Every board offers Favorites only in its sort menu.
//
// The boards it sets up itself show these:
//   - the Albums boards at 80x24 list the local files, with or without the source or sort menu
//     open. Others list one artist's local albums, or a Navidrome server in each loading and
//     failure state.
//   - the Albums boards of the full layout list the local files, with or without the source menu
//     open, or Navidrome's albums with the sort menu open. The added times count from
//     library.BoardNow.
//   - the Search boards show the search for "boards", of every source or of Navidrome alone.
//   - the Queue board shows its queue with the cursor on Black Milk.
//   - the Sources board shows the cards of its sources.
//   - the album detail board shows Mezzanine's tracks.
//   - the help overlay board shows the overlay over the Albums board.
//   - the grid board shows the Albums board's albums as cards, with Jellyfin offline.
//   - the Artists board shows Massive Attack's albums with Mezzanine in focus.
//   - the Tracks board shows the local files' tracks with the cursor on Reckoner.
//   - the Radio board lists its stations with NTS Radio 1 under the cursor.
//
// Other helpers set up the rest, one of these groups each:
//   - the add source menu, find and sidebar focus boards.
//   - the YouTube boards.
//   - the Navidrome Playlists board and the two-disc album board.
//   - the boards that mark favorites.
//   - the boards of gofi's own lists.
//   - the theme editor boards.
//   - the boards that edit sources and pick a browser.
//
// The other boards show no albums.
func designView(t *testing.T, file string) view {
	t.Helper()

	vw := view{
		tabs:    tabSpecs(),
		dialogs: boardDialogs(),
		lists: playlistsview.New(&panelview.Runtime{
			Ctx: t.Context(), Run: nil, Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil, State: nil,
			Gone: nil, Now: nil,
		}, playlistsview.Deps{Sources: func() []playlistsview.Source { return nil }}),
		now:    library.BoardNow,
		search: nil,
		queue:  queue.New(&panelview.Runtime{Player: nil, Call: nil, State: nil, Gone: nil}),
		lineup: designMenu(),
		tab:    panelview.TabAlbums,
		active: 0,
		upNext: upnext.New(table.NewQueueCursor(nil, nil, nil), nil, nil),
		addTo: addto.New(addto.Deps{
			Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
		}),
	}

	vw.register(panelview.TabQueue, vw.queue)

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	width, height := boardSize(board)
	src := source.Connection{
		Browser: &library.AlbumsBrowser{}, Key: source.LocalKey, Name: localName, Sorts: index.AlbumSorts(),
	}

	if strings.HasPrefix(board, "albums-80x24-") {
		src.Key, src.Name = designtest.ServerKey, boardServerName
	}

	vw.albums = newBoardAlbums(t, &src, width, height)

	if sortMenuBoard(t, &vw, board) || featureBoard(t, &vw, board) || settingsSectionBoard(t, &vw, board) ||
		radioBoard(t, &vw, board) || youtubeBoard(t, &vw, board) || playlistsBoard(t, &vw, board) ||
		favoritesBoard(t, &vw, board) || ownBoard(t, &vw, board) || themeEditorBoard(t, &vw, board) ||
		editBoard(t, &vw, board) || soundcloudBoard(t, &vw, board) {
		return registered(vw)
	}

	switch board {
	case "albums-80x24-source-menu", "albums-120x36-source-menu", "albums-200x50-source-menu":
		// The boards highlight Moon Safari, the third album, and open the menu on Local.
		vw.albums = localBoardAlbums(t, width, height)
		openMenu(t, vw.albums, keymap.SourceMenu)
	case "albums-120x36-playing", "albums-200x50-playing", "help-overlay-120x36", "compact-albums-80x24":
		// The boards highlight Moon Safari, the third album.
		vw.albums = localBoardAlbums(t, width, height)
		vw.help.Open = board == "help-overlay-120x36"
	case "albums-80x24-first-page-loading":
		vw.albums.Load()
	case "albums-80x24-rows-loading":
		files := &library.AlbumsBrowser{Listing: library.RowsLoadingAlbums(), Total: library.RowsLoadingTotal}
		vw.albums = boardAlbumsView(t, src.Key, src.Name, src.Sorts, files, width, height)
		// The board highlights Tomorrow’s Harvest, the third row shown, with the second page
		// still loading.
		clickAlbums(t, vw.albums, albumsview.RowZone{Index: 106})
		clickAlbums(t, vw.albums, albumsview.RowZone{Index: 96})
	case "albums-80x24-artist":
		files := &library.AlbumsBrowser{
			ByArtist: map[string][]catalog.Album{library.AlbumsArtist: library.ArtistAlbums()},
		}

		src.Browser, src.Key, src.Name = files, source.LocalKey, localName
		vw.albums = newBoardAlbums(t, &src, width, height)
		vw.albums.Filter(albumsview.Artist{Ref: library.AlbumsArtist, Name: library.AlbumsArtist})
		vw.albums.Show()
		settleAlbums(t, vw.albums, vw.albums.Load())
		// The board highlights Geogaddi, the third album.
		settleAlbums(t, vw.albums, clickAlbums(t, vw.albums, albumsview.RowZone{Index: 2}))
	case "search-80x24":
		vw.search = compactSearchState(t, searchRows(layout.CompactMinHeight))
		// The board highlights the first album, one row below the artist, with the results in
		// focus.
		vw.search.Key(keymap.Down, "")
		vw.search.Key(keymap.Down, "")
	case "queue-120x36":
		st := designtest.QueueState()
		vw.tab = panelview.TabQueue
		vw.queue = boardQueueState(t, &st, layout.PanelHeight(36))
		vw.marks = queueBoardMarks(&st)
	case "album-detail-120x36":
		vw.albums = localBoardAlbums(t, width, height)
		vw.albums = detailBoardState(t)
		vw.register(panelview.TabAlbums, vw.albums)
	case "albums-grid-120x36":
		// The board highlights Moon Safari, the third album.
		vw.albums = localBoardAlbums(t, width, height)
		cmd, ok := vw.albums.Key(keymap.ViewToggle, "")
		require.True(t, ok)
		settleAlbums(t, vw.albums, cmd)

		vw.lineup[1].Status = source.StatusOffline
	case "notifications-errors-120x36":
		// The board shows its toasts over the Albums board, with Moon Safari highlighted.
		vw.albums = localBoardAlbums(t, width, height)
		vw.toasts = boardToasts()
	case "settings-appearance-120x36", "flow-import-theme-120x36":
		vw.settings = boardSettings(t)
		showDialog(&vw, flowBoardDialog(t, board))
	case "search-120x36", "search-120x36-single-source":
		vw.search = wideSearchState(t, searchRows(36))
		if board == "search-120x36-single-source" {
			vw.search = scopedBoardState(t, searchRows(36))
		}

		// The boards highlight the first album, one row below the artist.
		vw.search.Key(keymap.Down, "")
		vw.search.Key(keymap.Down, "")

		if board == "search-120x36" {
			markSearchBoard(&vw)
		}
	case "artists-120x36":
		vw.tab = panelview.TabArtists
		vw.artists, _, _ = artistsBoardState(t)
		vw.lineup = artistsLineup()
		vw.register(panelview.TabArtists, vw.artists)
	case "artists-120x36-adding":
		vw.tab = panelview.TabArtists
		vw.artists = artistsAddingBoardState(t)
		vw.lineup = artistsLineup()
		vw.register(panelview.TabArtists, vw.artists)
	case "tracks-120x36":
		vw.tab = panelview.TabTracks
		vw.tracks = boardTrackView(t)
		vw.register(panelview.TabTracks, vw.tracks)
		vw.lineup = tracksLineup()
	case "sources-120x36", "flow-add-navidrome-120x36", "flow-add-navidrome-120x36-api-key",
		"flow-link-plex-120x36", "flow-jellyfin-quick-connect-120x36", "flow-keyring-unavailable-120x36",
		"flow-add-youtube-120x36", "flow-add-youtube-120x36-google-code":
		boardSources(t).show(&vw)
		showDialog(&vw, flowBoardDialog(t, board))
	case "first-run-120x36":
		showDialog(&vw, welcomeBoard(t))
		vw.lineup = designMenu()[:1]
	case "radio-120x36":
		st := radiotest.ScreenPlayback()
		vw.tab = panelview.TabRadio
		vw.radio = radioBoardView(t, &st)
		vw.register(panelview.TabRadio, vw.radio)
	case "albums-80x24-load-failed":
		files := &library.AlbumsBrowser{Err: errWindowLoad, Total: catalog.TotalUnknown}
		vw.albums = boardAlbumsView(t, src.Key, src.Name, src.Sorts, files, width, height)
	case "albums-80x24-page-failed":
		vw.albums = pageFailedAlbums(t, &src, width, height)
	default:
		// The mini player and too small boards show no albums.
	}

	return registered(vw)
}

// boardDialogMsg asks a board's dialog host for the dialog it carries.
type boardDialogMsg struct {
	// dialog is the dialog, or nil for none.
	dialog dialog.Dialog
}

// boardDialogs returns the dialog host of a board, which opens the dialog each [boardDialogMsg]
// carries, and closes and repaints nothing else.
//
// Returns:
//   - *dialog.Host: the host.
func boardDialogs() *dialog.Host {
	open := func(_ *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
		asked, ok := msg.(boardDialogMsg)

		return asked.dialog, nil, ok
	}

	return dialog.NewHost(&dialog.HostDeps{
		Runtime: nil, Toasts: nil, CloseSettings: func() {}, Repaint: func() {},
		Specs: func() []dialog.Spec { return []dialog.Spec{{Open: open, Land: nil, Stray: nil}} },
	})
}

// showDialog opens a dialog over a board, as the host opens it for an ask in the full layout.
//
// The first run's Welcome dialog opens beneath the others, and any other dialog over the screen.
//
// Parameters:
//   - vw: the board's TUI state.
//   - shown: the dialog, or nil for none.
func showDialog(vw *view, shown dialog.Dialog) {
	vw.dialogs.Ask(boardDialogMsg{dialog: shown}, layout.FullMinWidth, layout.FullMinHeight)
}

// registered makes a board's Albums, Playlists, Artists and Tracks views their tabs' parts, as the
// model does.
//
// Parameters:
//   - vw: the board's TUI state.
//
// Returns:
//   - view: the state with the parts registered.
func registered(vw view) view {
	vw.register(panelview.TabAlbums, vw.albums)
	vw.register(panelview.TabPlaylists, vw.lists)

	if vw.artists != nil {
		vw.register(panelview.TabArtists, vw.artists)
	}

	if vw.tracks != nil {
		vw.register(panelview.TabTracks, vw.tracks)
	}

	return vw
}

// openMenu opens a menu of a part's pickers with its key, as a board shows it open.
//
// Parameters:
//   - t: the test.
//   - part: the part.
//   - key: the menu's key, such as ctrl+s for the source menu.
func openMenu(t *testing.T, part panelview.View, key string) {
	t.Helper()

	_, ok := part.Key(key, "")
	require.True(t, ok)
	require.True(t, part.Menu())
}

// sortMenuBoard sets up the TUI state of the sort menu boards, which open the menu on recently
// added with Moon Safari, the third album, highlighted. The 80x24 board lists the local files' four
// orders. The 120x36 board lists Navidrome's albums and its six orders, so its count reads
// Navidrome's. The playing album plays from the local files, so it shows no marker there.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a sort menu board.
func sortMenuBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "albums-80x24-sort-menu":
		vw.albums = localBoardAlbums(t, layout.CompactMinWidth, layout.CompactMinHeight)
	case "albums-120x36-sort-menu":
		albums := library.BoardAlbums()
		for i := range albums {
			albums[i].Source = designtest.ServerKey
		}

		files := &library.AlbumsBrowser{Listing: albums, Total: menuServerCount}
		vw.albums = boardAlbumsView(t, designtest.ServerKey, boardServerName, catalog.AlbumSorts(), files, 120, 36)
		vw.active = 2

		settleAlbums(t, vw.albums, clickAlbums(t, vw.albums, albumsview.RowZone{Index: library.AlbumsCursor}))
	default:
		return false
	}

	openMenu(t, vw.albums, keymap.SortMenu)

	return true
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Navidrome at its host, Jellyfin not checked yet,
// and Plex waiting to be signed in to.
func designMenu() []sourcelist.Choice {
	return []sourcelist.Choice{
		{Key: source.LocalKey, Name: localName, Count: menuLocalCount, Status: source.StatusConnected, Counted: true},
		{Key: "jellyfin:1", Name: "Jellyfin", Count: 0, Status: source.StatusUnchecked, Counted: false},
		{
			Key: designtest.ServerKey, Name: boardServerName, Host: boardServerHost, Count: menuServerCount,
			Status: source.StatusConnected, Counted: true,
		},
		{Key: "plex:2", Name: "Plex", Count: 0, Status: source.StatusSignIn, Counted: false},
	}
}

// compactSearchState returns the search the 80x24 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin failed with HTTP 500.
//   - Navidrome is still searching.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func compactSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				jellyfinKey:     {Err: library.ErrHTTP500, Took: 30 * time.Millisecond},
			},
			Pending: []string{navidromeKey},
		},
	})
}

// wideSearchState returns the search the 120x36 board shows for "boards":
//   - Local answered in 18 ms.
//   - Jellyfin is still searching.
//   - Navidrome timed out.
//   - Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchview.State: the search, with the input in focus.
func wideSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: library.SearchResults(), Took: 18 * time.Millisecond},
				navidromeKey:    {Err: search.ErrTimedOut, Took: 5 * time.Second},
			},
			Pending: []string{jellyfinKey},
		},
	})
}

// markSearchBoard marks the favorites of the 120x36 Search board: the albums Music Has the
// Right to Children and Tomorrow’s Harvest, and the tracks Roygbiv and Music Is Math.
//
// Parameters:
//   - vw: the state to set up, which shows the board's search.
func markSearchBoard(vw *view) {
	for album := range vw.search.Albums() {
		if slices.Contains([]string{"Music Has the Right to Children", "Tomorrow’s Harvest"}, album.Title) {
			vw.marks.Set(favorites.AlbumKey(&album), true)
		}
	}

	for track := range vw.search.Tracks() {
		if slices.Contains([]string{"Roygbiv", "Music Is Math"}, track.Title) {
			vw.marks.Set(favorites.TrackKey(track.Source, track.Ref), true)
		}
	}
}

// scopedBoardState returns the search the 120x36 single-source board shows for "boards", scoped to
// Navidrome. Navidrome answered in 41 ms with one artist, nine albums and 50 tracks, the most a
// search of one source asks it for. The panel is rows lines tall inside.
func scopedBoardState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	board := library.SearchResults()
	found := catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums),
		Tracks:  slices.Clone(board.Tracks[:10]),
	}

	for _, album := range []catalog.Album{
		{Title: "Twoism", Year: 1995}, {Title: "Hi Scores", Year: 1996}, {Title: "Peel Session", Year: 1999},
	} {
		album.Source, album.Ref, album.Artist = "subsonic:1", album.Title, "Boards of Canada"
		found.Albums = append(found.Albums, album)
	}

	found.Tracks = append(found.Tracks, catalog.Track{
		Source: "subsonic:1", Ref: "tr-11", Title: "Turquoise Hexagon Sun", Artist: "Boards of Canada",
		Album: "Hi Scores", Duration: designtest.MinSec(5, 7),
	})

	for len(found.Tracks) < scopeLimit {
		found.Tracks = append(found.Tracks, board.Tracks[len(found.Tracks)%len(board.Tracks)])
	}

	return boardSearch(t, &searchBoard{
		members: library.IdleSearchMembers(t), query: "boards", scope: navidromeKey, rows: rows,
		asker: library.SearchAsker{
			Answers: map[string]search.Answer{navidromeKey: {Results: found, Took: 41 * time.Millisecond}},
		},
	})
}

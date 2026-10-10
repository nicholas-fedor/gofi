// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// frameRegion returns the cells of a design frame under testdata/design that fall in area, one
// string per row, for the tests that draw one panel of a board alone.
//
// Parameters:
//   - t: the test.
//   - file: the file name of the frame.
//   - area: the cells to cut.
//
// Returns:
//   - []string: the rows of the region.
func frameRegion(t *testing.T, file string, area *rect) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", file))
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	require.GreaterOrEqual(t, len(lines), area.row+area.height)

	region := make([]string, 0, area.height)
	for _, line := range lines[area.row : area.row+area.height] {
		cells := []rune(line)
		require.GreaterOrEqual(t, len(cells), area.col+area.width)

		region = append(region, string(cells[area.col:area.col+area.width]))
	}

	return region
}

// designView returns the TUI state each design board shows, chosen by its file name. Every board
// lists the sources of the source menu boards, with the local files active. The Albums boards
// at 80x24 list the local files, with or without the source menu open, one artist's local
// albums, or a Navidrome server in each loading and failure state. The Albums boards of the
// full layout list the local files, with or without the source menu open. The Search board
// shows the search for "boards". The Queue board shows its queue with the cursor on Black
// Milk, the Sources board the cards of its sources, and the album detail board Mezzanine's
// tracks. The help overlay board shows the overlay over the Albums board, and the grid board
// the Albums board's albums as cards, with Jellyfin offline. The Artists board shows Massive
// Attack's albums with Mezzanine in focus, and the Tracks board the local files' tracks with
// the cursor on Reckoner. The other boards show no albums.
func designView(t *testing.T, file string) view {
	t.Helper()

	vw := view{
		albums:    newWindow[sources.Album](defaultPageSize),
		search:    nil,
		queue:     newQueueState(nil, nil),
		artist:    artistFilter{ref: "", name: ""},
		source:    localName,
		lineup:    designMenu(),
		menu:      sourceMenu{entries: nil, cursor: 0, open: false},
		albumList: list{cursor: 0, offset: 0},
		tab:       tabAlbums,
		active:    0,
		cursor:    0,
		searching: false,
		typing:    false,
	}

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	if strings.HasPrefix(board, "albums-80x24-") {
		vw.source = boardServerName
	}

	switch board {
	case "albums-80x24-source-menu":
		vw.source = localName
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album, and opens the menu on Local.
		vw.albumList.cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "albums-120x36-playing", "albums-200x50-playing", "help-overlay-120x36":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The boards highlight Moon Safari, the third album.
		vw.albumList.cursor = 2
		vw.help.open = board == "help-overlay-120x36"
	case "albums-120x36-source-menu", "albums-200x50-source-menu":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.albumList.cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "compact-albums-80x24":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.albumList.cursor = 2
	case "albums-80x24-first-page-loading":
		vw.albums.missing(0, listRows(compactMinHeight))
	case "albums-80x24-rows-loading":
		deliver(vw.albums, 0, listingPage(rowsLoadingAlbums(), 0, rowsLoadingTotal))
		// The board highlights Tomorrow’s Harvest, the third row shown.
		vw.albumList = list{cursor: 96, offset: 94}
	case "albums-80x24-artist":
		vw.source = localName
		vw.artist = artistFilter{ref: boardArtist, name: boardArtist}
		deliver(vw.albums, 0, sources.Page[sources.Album]{Items: artistAlbums(), Total: len(artistAlbums())})
		// The board highlights Geogaddi, the third album.
		vw.albumList.cursor = 2
	case "search-80x24":
		vw.search = boardState(t, searchRows(compactMinHeight))
		// The board highlights the first album, one row below the artist, with the results in
		// focus.
		vw.search.move("down")
		vw.searching = true
	case "queue-120x36":
		st := queueBoardState()
		vw.tab = tabQueue
		vw.queue = boardQueueState(&st, panelHeight(36))
	case "album-detail-120x36":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.detail = detailBoardState(t)
	case "albums-grid-120x36":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.albumList.cursor = 2
		vw.grid = newAlbumGrid(nil)
		vw.grid.on = true
		vw.lineup[1].status = StatusOffline
	case "artists-120x36":
		vw.tab = tabArtists
		vw.artists, _, _ = artistsBoardState(t)
	case "tracks-120x36":
		vw.tab = tabTracks
		vw.tracks = boardTrackView(t)
	case "sources-120x36":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup)
	case "albums-80x24-load-failed":
		failPage(vw.albums, 0)
	case "albums-80x24-page-failed":
		for index := range pageFailedLoaded / defaultPageSize {
			deliver(vw.albums, index, listingPage(pageFailedAlbums(), index, sources.TotalUnknown))
		}

		failPage(vw.albums, pageFailedLoaded/defaultPageSize)
		// The board highlights Disintegration, the third row shown.
		vw.albumList = list{cursor: 490, offset: 488}
	default:
		// The mini player and too small boards show no albums.
	}

	return vw
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Jellyfin not checked yet, and Plex waiting to be
// signed in to.
func designMenu() []menuEntry {
	return []menuEntry{
		{key: local.Name, name: localName, count: menuLocalCount, status: StatusConnected, counted: true},
		{key: "jellyfin:1", name: "Jellyfin", count: 0, status: StatusUnchecked, counted: false},
		{key: boardServerKey, name: boardServerName, count: menuServerCount, status: StatusConnected, counted: true},
		{key: "plex:2", name: "Plex", count: 0, status: StatusSignIn, counted: false},
	}
}

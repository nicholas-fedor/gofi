// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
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
func frameRegion(t *testing.T, file string, area *layout.Rect) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", file))
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	require.GreaterOrEqual(t, len(lines), area.Row+area.Height)

	region := make([]string, 0, area.Height)
	for _, line := range lines[area.Row : area.Row+area.Height] {
		cells := []rune(line)
		require.GreaterOrEqual(t, len(cells), area.Col+area.Width)

		region = append(region, string(cells[area.Col:area.Col+area.Width]))
	}

	return region
}

// designView returns the TUI state each design board shows, chosen by its file name. Every board
// lists the sources of the source menu boards, with the local files active and their album
// orders offered. The Albums boards at 80x24 list the local files, with or without the source
// or sort menu open, one artist's local albums, or a Navidrome server in each loading and failure
// state. The Albums boards of the full layout list the local files, with or without the source
// menu open, or Navidrome's albums with the sort menu open, and the added times count from
// designNow. The Search boards show the search for "boards", of every source or of Navidrome
// alone. The Queue board shows its queue with the cursor on Black
// Milk, the Sources board the cards of its sources, and the album detail board Mezzanine's
// tracks. The help overlay board shows the overlay over the Albums board, and the grid board
// the Albums board's albums as cards, with Jellyfin offline. The Artists board shows Massive
// Attack's albums with Mezzanine in focus, and the Tracks board the local files' tracks with
// the cursor on Reckoner. The Radio board lists its stations with NTS Radio 1 under the cursor.
// The add source menu, find and sidebar focus boards show what featureBoard sets up, the YouTube
// boards what youtubeBoard sets up, the Navidrome Playlists board and the two-disc album board
// what playlistsBoard sets up, the boards that mark favorites what favoritesBoard sets up, and
// the boards of gofi's own lists what ownBoard sets up, and the theme editor boards what
// themeEditorBoard sets up, and the boards that edit sources and pick a browser what editBoard
// sets up. Every board offers Favorites only in its
// sort menu. The other boards show no albums.
func designView(t *testing.T, file string) view {
	t.Helper()

	vw := view{
		shelf:     shelf{albums: paging.NewWindow[sources.Album](paging.DefaultPageSize), source: localName},
		lists:     newPlaylistsState(t.Context()),
		now:       designNow,
		search:    nil,
		queue:     newQueueState(nil, nil),
		artist:    artistFilter{ref: "", name: ""},
		lineup:    designMenu(),
		menu:      sourceMenu{entries: nil, cursor: 0, open: false},
		sort:      newSortMenu(),
		tab:       tabAlbums,
		active:    0,
		cursor:    0,
		searching: false,
		typing:    false,
	}

	vw.sort.offer(local.AlbumSorts())
	vw.sort.liked = true

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	if strings.HasPrefix(board, "albums-80x24-") {
		vw.shelf.source = boardServerName
	}

	if sortMenuBoard(t, &vw, board) || featureBoard(t, &vw, board) || settingsSectionBoard(t, &vw, board) ||
		radioBoard(t, &vw, board) || youtubeBoard(t, &vw, board) || playlistsBoard(t, &vw, board) ||
		favoritesBoard(t, &vw, board) || ownBoard(t, &vw, board) || themeEditorBoard(t, &vw, board) ||
		editBoard(t, &vw, board) || soundcloudBoard(t, &vw, board) {
		return vw
	}

	switch board {
	case "albums-80x24-source-menu":
		vw.shelf.source = localName
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album, and opens the menu on Local.
		vw.shelf.albumList.Cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "albums-120x36-playing", "albums-200x50-playing", "help-overlay-120x36":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The boards highlight Moon Safari, the third album.
		vw.shelf.albumList.Cursor = 2
		vw.help.Open = board == "help-overlay-120x36"
	case "albums-120x36-source-menu", "albums-200x50-source-menu":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.shelf.albumList.Cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "compact-albums-80x24":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.shelf.albumList.Cursor = 2
	case "albums-80x24-first-page-loading":
		vw.shelf.albums.Missing(0, listRows(layout.CompactMinHeight))
	case "albums-80x24-rows-loading":
		deliver(vw.shelf.albums, 0, listingPage(rowsLoadingAlbums(), 0, rowsLoadingTotal))
		// The board highlights Tomorrow’s Harvest, the third row shown.
		vw.shelf.albumList = paging.Position{Cursor: 96, Offset: 94}
	case "albums-80x24-artist":
		vw.shelf.source = localName
		vw.artist = artistFilter{ref: boardArtist, name: boardArtist}
		deliver(vw.shelf.albums, 0, sources.Page[sources.Album]{Items: artistAlbums(), Total: len(artistAlbums())})
		// The board highlights Geogaddi, the third album.
		vw.shelf.albumList.Cursor = 2
	case "search-80x24":
		vw.search = boardState(t, searchRows(layout.CompactMinHeight))
		// The board highlights the first album, one row below the artist, with the results in
		// focus.
		vw.search.move("down")
		vw.searching = true
	case "queue-120x36":
		st := queueBoardState()
		vw.tab = tabQueue
		vw.queue = boardQueueState(&st, panelHeight(36))
		vw.marks = *queueBoardMarks(&st)
	case "album-detail-120x36":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.shelf.detail = detailBoardState(t)
	case "albums-grid-120x36":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.shelf.albumList.Cursor = 2
		vw.shelf.grid = newAlbumGrid(nil)
		vw.shelf.grid.on = true
		vw.lineup[1].status = StatusOffline
	case "notifications-errors-120x36":
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board shows its toasts over the Albums board, with Moon Safari highlighted.
		vw.shelf.albumList.Cursor = 2
		vw.toasts = boardToasts()
	case "settings-appearance-120x36", "flow-import-theme-120x36":
		vw.settings = boardCursorRig(t).state
		vw.dialog = flowBoardDialog(t, board)
	case "search-120x36", "search-120x36-single-source":
		vw.search = wideSearchState(t, searchRows(36))
		if board == "search-120x36-single-source" {
			vw.search = scopedBoardState(t, searchRows(36))
		}

		// The boards highlight the first album, one row below the artist.
		vw.search.move("down")
		vw.searching = true

		if board == "search-120x36" {
			markSearchBoard(&vw)
		}
	case "artists-120x36":
		vw.tab = tabArtists
		vw.artists, _, _ = artistsBoardState(t)
		vw.lineup = artistsLineup()
	case "tracks-120x36":
		vw.tab = tabTracks
		vw.tracks = boardTrackView(t)
		vw.lineup = tracksLineup()
	case "sources-120x36", "flow-add-navidrome-120x36", "flow-link-plex-120x36", "flow-jellyfin-quick-connect-120x36",
		"flow-keyring-unavailable-120x36", "flow-add-youtube-120x36", "flow-add-youtube-120x36-google-code":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup, kindAlbums)
		vw.dialog = flowBoardDialog(t, board)
	case "first-run-120x36":
		vw.welcome = welcomeBoard(t)
		vw.lineup = designMenu()[:1]
	case "radio-120x36":
		st := radioScreenPlayback()
		vw.tab = tabRadio
		vw.radio = radioBoardView(t, &st)
	case "albums-80x24-load-failed":
		failPage(vw.shelf.albums, 0)
	case "albums-80x24-page-failed":
		for index := range pageFailedLoaded / paging.DefaultPageSize {
			deliver(vw.shelf.albums, index, listingPage(pageFailedAlbums(), index, sources.TotalUnknown))
		}

		failPage(vw.shelf.albums, pageFailedLoaded/paging.DefaultPageSize)
		// The board highlights Disintegration, the third row shown.
		vw.shelf.albumList = paging.Position{Cursor: 490, Offset: 488}
	default:
		// The mini player and too small boards show no albums.
	}

	return vw
}

// sortMenuBoard sets up the TUI state of the sort menu boards, which open the menu on recently
// added with Moon Safari, the third album, highlighted. The 80x24 board lists the local files'
// four orders. The 120x36 board lists Navidrome's albums and its six orders, so its count reads
// Navidrome's and the playing album, which plays from the local files, shows no marker.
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
		vw.shelf.source = localName
		deliver(vw.shelf.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
	case "albums-120x36-sort-menu":
		albums := designAlbums()
		for i := range albums {
			albums[i].Source = boardServerKey
		}

		vw.shelf.source, vw.active = boardServerName, 2
		vw.sort.offer(listing.AlbumSorts())
		deliver(vw.shelf.albums, 0, listingPage(albums, 0, menuServerCount))
	default:
		return false
	}

	vw.shelf.albumList.Cursor = 2
	vw.sort.open = true

	return true
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Navidrome at its host, Jellyfin not checked yet,
// and Plex waiting to be signed in to.
func designMenu() []menuEntry {
	return []menuEntry{
		{key: sources.LocalKey, name: localName, count: menuLocalCount, status: StatusConnected, counted: true},
		{key: "jellyfin:1", name: "Jellyfin", count: 0, status: StatusUnchecked, counted: false},
		{
			key: boardServerKey, name: boardServerName, host: boardServerHost, count: menuServerCount,
			status: StatusConnected, counted: true,
		},
		{key: "plex:2", name: "Plex", count: 0, status: StatusSignIn, counted: false},
	}
}

// wideSearchState returns the search the 120x36 board shows for "boards": Local answered in
// 18 ms, Jellyfin is still searching, Navidrome timed out and Plex is out of search.
//
// Parameters:
//   - t: the test.
//   - rows: the lines inside the panel.
//
// Returns:
//   - *searchState: the search.
func wideSearchState(t *testing.T, rows int) *searchState {
	t.Helper()

	s := newSearchState(t.Context(), idleMembers(t))
	s.resize(rows)
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(searchTickMsg{gen: s.gen}), 3)

	for _, msg := range []searchAnswerMsg{
		{key: "local", answer: search.Answer{Results: boardResults(), Took: 18 * time.Millisecond}, gen: s.gen},
		{key: "navidrome:1", answer: search.Answer{Err: search.ErrTimedOut, Took: 5 * time.Second}, gen: s.gen},
	} {
		s.answer(&msg)
	}

	return s
}

// markSearchBoard marks the favorites of the 120x36 Search board: the albums Music Has the
// Right to Children and Tomorrow’s Harvest, and the tracks Roygbiv and Music Is Math.
//
// Parameters:
//   - vw: the state to set up, which shows the board's search.
func markSearchBoard(vw *view) {
	for i := range vw.search.groups {
		results := &vw.search.groups[i].results

		for j := range results.Albums {
			if slices.Contains([]string{"Music Has the Right to Children", "Tomorrow’s Harvest"}, results.Albums[j].Title) {
				vw.marks.set(albumMark(&results.Albums[j]), true)
			}
		}

		for j := range results.Tracks {
			if slices.Contains([]string{"Roygbiv", "Music Is Math"}, results.Tracks[j].Title) {
				vw.marks.set(trackMark(results.Tracks[j].Source, results.Tracks[j].Ref), true)
			}
		}
	}
}

// scopedBoardState returns the search the 120x36 single-source board shows for "boards", scoped
// to Navidrome, which answered in 41 ms with one artist, nine albums and 50 tracks, the most a
// search of one source asks it for. The panel is rows lines tall inside.
func scopedBoardState(t *testing.T, rows int) *searchState {
	t.Helper()

	board := boardResults()
	found := sources.Results{
		Artists: []sources.Artist{{Source: "navidrome:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums),
		Tracks:  slices.Clone(board.Tracks[:10]),
	}

	for _, album := range []sources.Album{
		{Title: "Twoism", Year: 1995}, {Title: "Hi Scores", Year: 1996}, {Title: "Peel Session", Year: 1999},
	} {
		album.Source, album.Ref, album.Artist = "navidrome:1", album.Title, "Boards of Canada"
		found.Albums = append(found.Albums, album)
	}

	found.Tracks = append(found.Tracks, sources.Track{
		Source: "navidrome:1", Ref: "tr-11", Title: "Turquoise Hexagon Sun", Artist: "Boards of Canada",
		Album: "Hi Scores", Duration: mmss(5, 7),
	})

	for len(found.Tracks) < searchLimitOne {
		found.Tracks = append(found.Tracks, board.Tracks[len(found.Tracks)%len(board.Tracks)])
	}

	s := newSearchState(t.Context(), idleMembers(t))
	s.resize(rows)
	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("navidrome:1"))))
	require.Len(t, answers, 1)

	answers[0].answer = search.Answer{Results: found, Took: 41 * time.Millisecond}
	s.answer(&answers[0])

	return s
}

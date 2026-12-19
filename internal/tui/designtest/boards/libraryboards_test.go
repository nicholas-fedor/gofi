// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// libraryBoards returns how the rig builds the album detail, Artists and Tracks boards:
//   - the album detail boards, with Mezzanine's tracks, three of them picked, or OK Computer
//     OKNOTOK's two discs.
//   - Mezzanine's detail with the Add to playlist menu open over it.
//   - the Artists boards, with Massive Attack's albums.
//   - the Tracks board, with the local files' tracks, with the track menu or the menu of what
//     plays open over it, with four tracks picked, alone or with their menu open, and with the
//     pointer resting on a cut album.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func libraryBoards(board string) (boardBuild, bool) {
	switch board {
	case "album-detail-120x36":
		return albumDetailBoard, true
	case "album-detail-120x36-discs":
		return discsBoard, true
	case "album-detail-120x36-add-to-playlist":
		return addToPlaylistBoard, true
	case "album-detail-120x36-selection":
		return detailSelectionBoard, true
	case "artists-120x36":
		return artistsBoard, true
	case "artists-120x36-context-menu":
		return artistsContextBoard, true
	case "artists-120x36-sort-menu":
		return artistsSortMenuBoard, true
	case "artists-120x36-adding":
		return artistsAddingBoard, true
	case "tracks-120x36":
		return tracksBoard, true
	case "tracks-120x36-context-menu":
		return tracksContextBoard, true
	case "tracks-120x36-player-menu":
		return tracksPlayerMenuBoard, true
	case "tracks-120x36-sleep-menu":
		return tracksSleepMenuBoard, true
	case "tracks-120x36-details":
		return tracksDetailsBoard, true
	case "tracks-120x36-selection":
		return tracksSelectionBoard, true
	case "tracks-120x36-selection-menu":
		return tracksSelectionMenuBoard, true
	case "tracks-120x36-unfold":
		return unfoldBoard, true
	default:
		return nil, false
	}
}

// tracksSelectionBoard builds the Tracks board with Glory Box to Reckoner picked. The t key marks
// the first of them, and shift and down pick the range down to Reckoner, where the cursor ends.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksSelectionBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBoard(t, board, width, height)
	r.Press(repeat(keymap.Up, library.TracksCursor-1)...)
	r.Press(keymap.Select)
	r.Press(repeat(keymap.SelectDown, library.TracksCursor-1)...)

	return r
}

// tracksSelectionMenuBoard builds the Tracks board with Glory Box to Reckoner picked and a right
// click on Reckoner, which opens the menu of the four tracks below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksSelectionMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksSelectionBoard(t, board, width, height)
	r.RightClick(contextCol, contextRow+library.TracksCursor)

	return r
}

// tracksPlayerMenuBoard builds the Tracks board with a right click on the player's title, which
// opens the menu of what plays above the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksPlayerMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBoard(t, board, width, height)
	r.RightClick(playerTitleCol, playerTitleRow)

	return r
}

// tracksSleepMenuBoard builds the Tracks board with a sleep timer set, which the header shows, and
// the timer's choices open from the menu of what plays: a right click on the player's title, then a
// click on Sleep timer….
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksSleepMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksPlayerMenuBoard(t, board, width, height)
	r.ClickAlone(r.Cell(caption.SleepTimerLabel))

	return r
}

// tracksContextBoard builds the Tracks board with a right click on Dissolved Girl, the row under
// the cursor, which opens the track's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBoard(t, board, width, height)
	r.RightClick(contextCol, contextRow)

	return r
}

// tracksDetailsBoard builds the Tracks board with the details of Dissolved Girl open, as its
// context menu's Details… entry opens them. gofi heard the track 12 times, the last time
// yesterday, and the details show those plays.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksDetailsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBuild(keepGirlPlays)(t, board, width, height)
	r.RightClick(contextCol, contextRow)
	r.Click(r.Cell("Details…"))

	return r
}

// keepGirlPlays gives a Tracks board a history in which gofi heard Dissolved Girl 12 times, a day
// apart, the last time a day before the boards' time.
//
// Parameters:
//   - t: the test.
//   - cfg: the board's config, whose history it sets.
func keepGirlPlays(t *testing.T, cfg *rig.Config) {
	t.Helper()

	cfg.History = history.NewLog(cfg.Session.Store)
	girl := queue.ItemOf(library.BoardTracks()[0])

	for day := range boardPlays {
		started := library.BoardNow().AddDate(0, 0, -boardPlays+day)
		require.NoError(t, cfg.History.Record(t.Context(), &history.Heard{
			Started: started, StreamTitle: "", Item: girl, Heard: girl.Duration,
		}))
	}
}

// boardPlays is how many times gofi heard Dissolved Girl on the details board.
const boardPlays = 12

// Where the context menu boards' right clicks land: on Dissolved Girl's title in the Tracks view, on
// Moon Safari's in the Albums view, on Massive Attack's name in the Artists view, on Late Night's
// in the Playlists view, on Roads' in Late Night's detail, on Teardrop's in the Queue view, on FIP's
// in the Radio view, on Ellinikos 93.2's in Browse, on Navidrome's card in the Sources view, on gofi
// Dark in the Appearance section, below the queue and on the full player's title.
const (
	// contextCol is the column of the right click.
	contextCol = 30
	// contextRow is the row of the right click in the Tracks view.
	contextRow = 4
	// albumsContextRow is the row of the right click in the Albums view.
	albumsContextRow = 6
	// artistsContextRow is the row of the right click in the Artists view.
	artistsContextRow = 18
	// playlistsContextRow is the row of the right click in the Playlists view.
	playlistsContextRow = 6
	// playlistDetailContextRow is the row of the right click in a playlist's detail.
	playlistDetailContextRow = 15
	// queueContextRow is the row of the right click in the Queue view.
	queueContextRow = 6
	// radioContextRow is the row of the right click in the Radio view.
	radioContextRow = 6
	// browseContextRow is the row of the right click in Browse.
	browseContextRow = 11
	// sourcesContextRow is the row of the right click in the Sources view.
	sourcesContextRow = 14
	// queueBlankCol is the column of the right click below the queue.
	queueBlankCol = 60
	// queueBlankRow is the row of the right click below the queue.
	queueBlankRow = 22
	// themeContextCol is the column of the right click in the Appearance section's theme list.
	themeContextCol = 50
	// themeContextRow is the row of the right click in the Appearance section's theme list.
	themeContextRow = 8
	// playerTitleCol is the column of the right click on the full player's title.
	playerTitleCol = 14
	// playerTitleRow is the row of the right click on the full player's title.
	playerTitleRow = 31
)

// albumDetailBoard builds the album detail board of Mezzanine, opened from its row, with its tracks
// landed and the cursor on Man Next Door.
var albumDetailBoard = detailBuild(nil)

// addToPlaylistBoard builds Mezzanine's detail with the Add to playlist menu open on gofi's own
// playlists, the newest first, as P opens it with the cursor on Man Next Door. The track that plays
// is a favorite.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func addToPlaylistBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := detailBuild(func(t *testing.T, cfg *rig.Config) {
		t.Helper()

		keepOwnPlaylists(t, cfg)
		keepCurrent(t, cfg, detailState())
	})(t, board, width, height)
	r.Press(keymap.AddTo)

	return r
}

// detailSelectionBoard builds Mezzanine's detail with Risingson, Inertia Creeps and Exchange picked
// by t, and the cursor moved on to Man Next Door.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func detailSelectionBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := albumDetailBoard(t, board, width, height)
	r.Press(repeat(keymap.Up, library.DetailCursor-1)...)
	r.Press(keymap.Select, keymap.Down, keymap.Down, keymap.Select, keymap.Down, keymap.Select)
	r.Press(keymap.Down, keymap.Down)

	return r
}

// detailBuild returns the build of an album detail board whose config a function fills.
//
// Mezzanine's detail opens from its row, with its tracks landed and the cursor on Man Next Door.
//
// Parameters:
//   - keep: changes the config, such as by keeping favorites, or nil.
//
// Returns:
//   - boardBuild: the build.
func detailBuild(keep func(t *testing.T, cfg *rig.Config)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		srcs := designSources()
		srcs[0] = designSource(&library.AlbumsBrowser{
			Listing: library.BoardAlbums(), Total: library.AlbumsCount, Tracks: library.DetailTracks(),
		}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)

		cfg := designConfig(t, srcs)
		if keep != nil {
			keep(t, cfg)
		}

		r := openBoard(t, board, width, height, cfg)
		countServer(r)
		r.Press(keymap.Enter)
		r.Press(repeat(keymap.Down, library.DetailCursor)...)

		return r
	}
}

// artistsBoard builds the Artists board of the local files' artists, with the Albums column in
// focus.
//
// Massive Attack is under the artist cursor and Mezzanine under the album cursor. The sidebar
// counts the local files' artists, and none for Navidrome, whose artists were not listed.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func artistsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	srcs := designSources()
	srcs[0] = designSource(library.ArtistsBoard(), source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	r.Press("1")
	r.Press(repeat(keymap.Down, library.ArtistsArtistRow)...)
	r.Press(keymap.Right, keymap.ListDown, keymap.ListDown)

	return r
}

// artistsSortMenuBoard builds the Artists board with the sort menu open: the local files' artist
// orders, Name in use.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func artistsSortMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := artistsBoard(t, board, width, height)
	r.Press(keymap.SortMenu)

	return r
}

// artistsContextBoard builds the Artists board with a right click on Massive Attack, the artist under
// the cursor, which moves the focus to the Artists column and opens the artist's context menu.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func artistsContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := artistsBoard(t, board, width, height)
	r.RightClick(contextCol, artistsContextRow)

	return r
}

// artistsAddingBoard builds the Artists board adding Massive Attack's albums.
//
// Pressing "a" on the artist lists its five albums. The add of the first album is still running,
// and the focus is back on the Albums column.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func artistsAddingBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := artistsBoard(t, board, width, height)
	r.Press(keymap.Left)
	r.Update(r.Pressed(keymap.Add))
	r.Press(keymap.Right)

	return r
}

// tracksBoard builds the Tracks board of the local files' 8,412 tracks, with the cursor on Reckoner.
//
// The sidebar counts the tracks of the local files and of Navidrome, whose tracks were listed to
// their end before the local files were made active again.
var tracksBoard = tracksBuild(nil)

// tracksBuild returns the build of a Tracks board whose config a function fills.
//
// The Tracks view lists the local files' 8,412 tracks with the cursor on Reckoner. The sidebar
// counts the tracks of the local files and of Navidrome, whose tracks were listed to their end
// before the local files were made active again.
//
// Parameters:
//   - keep: changes the config, such as by keeping favorites, or nil.
//
// Returns:
//   - boardBuild: the build.
func tracksBuild(keep func(t *testing.T, cfg *rig.Config)) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		srcs := designSources()
		srcs[0] = designSource(&library.TracksBrowser{
			Browser: srcs[0].Browser, Err: nil, Listing: library.BoardTracks(), Queries: nil, Total: library.TracksTotal,
		}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)
		srcs[2] = designSource(&library.TracksBrowser{
			Browser: srcs[2].Browser, Err: nil, Listing: library.TrackListing(designtest.ServerKey, boardServerTracks),
			Queries: nil, Total: boardServerTracks,
		}, designtest.ServerKey, boardServerName, boardServerHost, srcs[2].Sorts, srcs[2].Status)

		cfg := designConfig(t, srcs)
		if keep != nil {
			keep(t, cfg)
		}

		r := openBoard(t, board, width, height, cfg)
		r.Press("3")
		countServer(r)
		r.Press(repeat(keymap.Down, library.TracksCursor)...)

		return r
	}
}

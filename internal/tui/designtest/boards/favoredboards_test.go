// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"slices"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// favoredBoards returns how the rig builds the boards that mark favorites.
//
// Each of these boards plays a favorite, which the player marks:
//   - the Tracks board with six favorite tracks, Reckoner just marked under its toast, and the
//     same board with the sort menu open.
//   - the Albums board listing the local files' twelve favorite albums alone, with the cursor on
//     Blue Lines.
//   - the Artists board with six favorite artists, two of Massive Attack's albums and two of
//     Mezzanine's tracks. The sidebar counts Navidrome's artists too, as they were listed once.
//   - the album detail board of Mezzanine, a favorite with three of its tracks, Man Next Door just
//     unmarked under its toast.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func favoredBoards(board string) (boardBuild, bool) {
	switch board {
	case "tracks-120x36-favorites":
		return favoriteMarked(tracksBuild(keepTracks)), true
	case "tracks-120x36-sort-menu":
		return tracksSortMenuBoard, true
	case "albums-120x36-favorites":
		return favoriteAlbumsBoard, true
	case "artists-120x36-favorites":
		return favoriteArtistsBoard, true
	case "album-detail-120x36-favorites":
		return favoriteMarked(detailBuild(keepDetail)), true
	default:
		return nil, false
	}
}

// tracksSortMenuBoard builds the Tracks board with its six favorite tracks and the sort menu open:
// the local files' track orders and, below a rule, Favorites only.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func tracksSortMenuBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := tracksBuild(keepTracks)(t, board, width, height)
	r.Press(keymap.SortMenu)

	return r
}

// TestContextMenuFavorite covers the favorite entry of a context menu:
//   - on the Tracks board with its favorite tracks, Unfavorite on a favorite, such as Glory Box,
//     and Favorite on any other track, such as La femme d'argent.
//   - on the Albums board listing the favorite albums alone, Unfavorite on Blue Lines.
//   - on the Artists board with its favorite artists, Unfavorite on Björk and Favorite on Air.
func TestContextMenuFavorite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := tracksBuild(keepTracks)(t, "tracks-120x36", 120, 36)

		col, row := r.Cell("Glory Box")
		r.RightClick(col, row)
		assert.Contains(t, r.Frame(), "Unfavorite", "a favorite")

		r.Press(keymap.Esc)

		col, row = r.Cell("La femme d’argent")
		r.RightClick(col, row)
		assert.Contains(t, r.Frame(), "│ Favorite ", "a track that is no favorite")
		assert.NotContains(t, r.Frame(), "Unfavorite")

		albums := favoriteAlbumsBoard(t, "albums-120x36-favorites", 120, 36)

		col, row = albums.Cell("Blue Lines")
		albums.RightClick(col, row)
		assert.Contains(t, albums.Frame(), "─ Blue Lines ─")
		assert.Contains(t, albums.Frame(), "Unfavorite", "a favorite album")

		artists := favoriteArtistsBoard(t, "artists-120x36-favorites", 120, 36)

		col, row = artists.Cell("Björk")
		artists.RightClick(col, row)
		assert.Contains(t, artists.Frame(), "Unfavorite", "a favorite artist")

		artists.Press(keymap.Esc)

		col, row = artists.Cell("Air")
		artists.RightClick(col, row)
		assert.Contains(t, artists.Frame(), "│ Favorite ", "an artist that is no favorite")
		assert.NotContains(t, artists.Frame(), "Add to playlist", "a playlist takes no artist")
	})
}

// favoriteMarked returns build with the favorite key pressed on the row under the cursor, whose
// toast stays up while the test reads the frame.
//
// Parameters:
//   - build: builds the board up to the key.
//
// Returns:
//   - boardBuild: the build.
func favoriteMarked(build boardBuild) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := build(t, board, width, height)
		r.HoldTimers()
		r.Press(keymap.Favorite)

		return r
	}
}

// boardFavoriteAlbums returns the local files' favorite albums as Favorites only lists them, newest
// first, each with its track count and length.
func boardFavoriteAlbums() []catalog.Album {
	order := []string{
		"In Rainbows", "Mezzanine", "Selected Ambient Works 85–92", "Music Has the Right to Children", "Blue Lines",
		"Ágætis byrjun", "Vespertine", "Loveless", "Kind of Blue", "Dummy", "Moon Safari", "Untrue",
	}

	all := library.BoardAlbums()
	albums := make([]catalog.Album, 0, len(order))

	for _, title := range order {
		at := slices.IndexFunc(all, func(album catalog.Album) bool { return album.Title == title })
		albums = append(albums, all[at])
	}

	return albums
}

// keepTracks keeps the favorites of the Tracks favorites board.
//
// They are Glory Box, Midnight in a Perfect World, Unfinished Sympathy, Svefn-g-englar and Only
// Shallow, and the track that plays. Reckoner is marked on the board.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps them.
func keepTracks(t *testing.T, cfg *rig.Config) {
	t.Helper()

	keepTitled(t, cfg, library.BoardTracks(),
		"Glory Box", "Midnight in a Perfect World", "Unfinished Sympathy", "Svefn-g-englar", "Only Shallow")
	keepCurrent(t, cfg, library.TracksPlayback())
}

// keepDetail keeps the favorites of the album detail favorites board.
//
// They are Mezzanine, its tracks Angel, Teardrop, Group Four and Man Next Door, and the track that
// plays. Man Next Door is unmarked on the board.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps them.
func keepDetail(t *testing.T, cfg *rig.Config) {
	t.Helper()

	// The detail shows Mezzanine as the Albums board's first row lists it.
	album := library.BoardAlbums()[0]
	keepFavorite(t, cfg, favorites.FromAlbum(&album))
	keepTitled(t, cfg, library.DetailTracks(), "Angel", "Teardrop", "Group Four", "Man Next Door")
	keepCurrent(t, cfg, detailState())
}

// favoriteAlbumsBoard builds the Albums favorites board, with the cursor on Blue Lines.
//
// Favorites only lists the local files' twelve favorite albums, newest first. Each shows its track
// count and length.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func favoriteAlbumsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	srcs := designSources()
	srcs[0] = designSource(&library.AlbumsBrowser{
		Listing: library.BoardAlbums(), Total: library.AlbumsCount, Counted: true,
	}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)

	cfg := designConfig(t, srcs)

	// The favorites list the newest first, and those added together the last added first.
	for _, album := range slices.Backward(boardFavoriteAlbums()) {
		keepFavorite(t, cfg, favorites.FromAlbum(&album))
	}

	// The track that plays takes a ref, which a favorite needs.
	st := stateFor(board + ".txt")
	st.Queue[st.Index()].Item.Ref = "/music/Massive Attack/Mezzanine/06 Dissolved Girl.flac"
	keepCurrent(t, cfg, st)

	r := openBoard(t, board, width, height, cfg)
	r.Send(live.StateMsg(st))
	countServer(r)
	// Favorites only follows the eight orders of the local files in the sort menu.
	r.Press(keymap.SortMenu)
	r.Press(repeat(keymap.Down, 8)...)
	r.Press(keymap.Enter)
	r.Press(repeat(keymap.Down, 4)...)

	return r
}

// favoriteArtistsBoard builds the Artists favorites board.
//
// Its favorites are Aphex Twin, Björk, Boards of Canada, Massive Attack, Radiohead and Sigur Rós,
// the albums Blue Lines and Mezzanine, and the tracks Teardrop and Group Four. Navidrome's 694
// artists were listed once before the local files'.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func favoriteArtistsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	files := library.ArtistsBoard()
	server := make([]catalog.Artist, 0, boardServerArtists)

	for i := range boardServerArtists {
		server = append(server, catalog.Artist{
			Source: designtest.ServerKey, Ref: "ar-" + strconv.Itoa(i), Name: "Artist " + strconv.Itoa(i), Albums: 0,
		})
	}

	srcs := designSources()
	srcs[0] = designSource(files, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)
	srcs[2] = designSource(&library.ArtistsBrowser{ArtistList: server, Total: boardServerArtists},
		designtest.ServerKey, boardServerName, boardServerHost, srcs[2].Sorts, srcs[2].Status)

	cfg := designConfig(t, srcs)

	for _, artist := range files.ArtistList {
		if slices.Contains([]string{"Aphex Twin", "Björk", "Boards of Canada", "Massive Attack", "Radiohead", "Sigur Rós"},
			artist.Name) {
			fav, err := favorites.Resolve(t.Context(), nil, nil,
				&favorites.Subject{Artist: artist, Kind: favorites.KindArtist})
			require.NoError(t, err)
			keepFavorite(t, cfg, fav)
		}
	}

	for _, albums := range files.AlbumLists {
		for _, album := range albums {
			if album.Title == "Blue Lines" || album.Title == "Mezzanine" {
				keepFavorite(t, cfg, favorites.FromAlbum(&album))
			}
		}
	}

	keepTitled(t, cfg, library.MezzanineTracks(), "Teardrop", "Group Four")
	keepCurrent(t, cfg, library.ArtistsPlayback())

	r := openBoard(t, board, width, height, cfg)
	r.Press("1")
	countServer(r)
	r.Press(repeat(keymap.Down, library.ArtistsArtistRow)...)
	r.Press(keymap.Right, keymap.ListDown, keymap.ListDown)

	return r
}

// keepTitled keeps the tracks of a listing with the titles given as favorites.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps them.
//   - tracks: the listing.
//   - titles: the titles of the favorites.
func keepTitled(t *testing.T, cfg *rig.Config, tracks []catalog.Track, titles ...string) {
	t.Helper()

	for i := range tracks {
		if slices.Contains(titles, tracks[i].Title) {
			item := queue.ItemOf(tracks[i])
			keepTrack(t, cfg, &item)
		}
	}
}

// keepCurrent keeps the item a playback state plays as a favorite, which the player marks.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps it.
//   - st: the state.
func keepCurrent(t *testing.T, cfg *rig.Config, st playback.State) {
	t.Helper()

	item, ok := st.CurrentItem()
	require.True(t, ok)

	keepTrack(t, cfg, &item)
}

// keepFavorite keeps a favorite.
//
// Parameters:
//   - t: the test.
//   - cfg: the config, whose favorites library keeps it.
//   - fav: the favorite.
func keepFavorite(t *testing.T, cfg *rig.Config, fav favorites.Favorite) {
	t.Helper()

	_, err := cfg.Favorites.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)
}

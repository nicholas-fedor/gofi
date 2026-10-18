// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// favoritesBoard sets up the TUI state of the boards that mark favorites: the Tracks board with
// six favorite tracks and the toast of Reckoner just marked, the Albums board listing the local
// files' twelve favorite albums alone with the cursor on Blue Lines, the Artists board with six
// favorite artists, two of Massive Attack's albums and two of Mezzanine's tracks, the album
// detail board of Mezzanine, a favorite with three of its tracks, under the toast of Man Next
// Door just unmarked, the album detail board with the Add to playlist menu open under Man Next
// Door, and the Radio board with three favorite stations listed first and the cursor on NTS Radio
// 1. Each board plays a favorite, which the player marks, and the Playlists boards are what
// ownBoard sets up.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func favoritesBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "tracks-120x36-favorites":
		vw.tab = tabTracks
		vw.tracks = boardTrackView(t)
		vw.lineup = tracksLineup()
		markTracks(vw, slices.Collect(vw.tracks.Tracks()), "Glory Box", "Midnight in a Perfect World", "Reckoner",
			"Unfinished Sympathy", "Svefn-g-englar", "Only Shallow")
		vw.toasts = boardToast(toastFavoredTitle, "Reckoner · Radiohead")
	case "albums-120x36-favorites":
		albums := boardFavoriteAlbums()
		files := &designtest.AlbumsBrowser{Listing: albums, Total: len(albums)}
		vw.albums = boardAlbumsView(t, sources.LocalKey, localName, local.AlbumSorts(), files, layout.FullMinWidth, 36)

		settleAlbums(t, vw.albums, vw.albums.ListFavorites())
		settleAlbums(t, vw.albums, clickAlbums(t, vw.albums, albumsview.RowZone{Index: 4}))

		for i := range albums {
			vw.marks.set(albumMark(&albums[i]), true)
		}
	case "artists-120x36-favorites":
		vw.tab = tabArtists
		vw.artists, _, _ = artistsBoardState(t)
		vw.lineup = browsedArtistsLineup()
		markArtistsBoard(vw)
	case "album-detail-120x36-favorites", "album-detail-120x36-add-to-playlist":
		vw.albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.detail = detailBoardState(t)
		detailFavoritesBoard(vw, board)
	case "radio-120x36-favorites":
		st := radioScreenPlayback()
		vw.tab = tabRadio
		vw.radio = favoriteRadioView(t, &st)
	default:
		return false
	}

	vw.marks.playing = boardPlayingMark(stateFor(board + ".txt"))

	return true
}

// detailFavoritesBoard sets up Mezzanine's detail of the album detail boards that mark
// favorites: the album and Angel, Teardrop and Group Four marked, and Man Next Door just
// unmarked, or the Add to playlist menu open on gofi's own playlists.
//
// Parameters:
//   - vw: the state to set up, which shows Mezzanine's detail.
//   - board: the board's name.
func detailFavoritesBoard(vw *view, board string) {
	if board == "album-detail-120x36-add-to-playlist" {
		vw.addTo = addToMenu{
			request: itemRequest(slices.Collect(vw.detail.Tracks())[vw.detail.Cursor()].Item()),
			names:   []string{"Late Night", "Road Trip 2026", "Sunday Morning", "Bristol Sound"}, cursor: 0, open: true,
		}

		return
	}

	album := vw.detail.Album()

	vw.marks.set(albumMark(&album), true)
	markTracks(vw, slices.Collect(vw.detail.Tracks()), "Angel", "Teardrop", "Group Four")
	vw.toasts = boardToast(toastUnfavoredTitle, "Man Next Door · Massive Attack")
}

// markArtistsBoard marks the favorites of the Artists favorites board: Aphex Twin, Björk, Boards
// of Canada, Massive Attack, Radiohead and Sigur Rós, Blue Lines and Mezzanine among Massive
// Attack's albums, and Teardrop and Group Four among Mezzanine's tracks.
//
// Parameters:
//   - vw: the state, whose Artists view lists the board's rows.
func markArtistsBoard(vw *view) {
	artists := []string{"Aphex Twin", "Björk", "Boards of Canada", "Massive Attack", "Radiohead", "Sigur Rós"}

	for artist := range vw.artists.Artists() {
		if slices.Contains(artists, artist.Name) {
			vw.marks.set(artistMark(&artist), true)
		}
	}

	for album := range vw.artists.Albums() {
		if album.Title == "Blue Lines" || album.Title == "Mezzanine" {
			vw.marks.set(albumMark(&album), true)
		}
	}

	markTracks(vw, slices.Collect(vw.artists.Tracks()), "Teardrop", "Group Four")
}

// markTracks marks the tracks of a listing with the titles given as favorites.
//
// Parameters:
//   - vw: the state whose marks to set.
//   - tracks: the listing.
//   - titles: the titles of the favorites.
func markTracks(vw *view, tracks []sources.Track, titles ...string) {
	for i := range tracks {
		if slices.Contains(titles, tracks[i].Title) {
			vw.marks.set(trackMark(tracks[i].Source, tracks[i].Ref), true)
		}
	}
}

// boardPlayingMark returns the mark of a board's current item, a favorite.
//
// Parameters:
//   - st: the board's playback state.
//
// Returns:
//   - playingMark: the mark.
func boardPlayingMark(st playback.State) playingMark {
	item, _ := st.CurrentItem()

	return playingMark{source: item.Source, ref: item.Ref, gen: 0, asking: false, favorite: true}
}

// boardToast returns the toasts of a board that shows one info toast.
//
// Parameters:
//   - title: the toast's title.
//   - body: the toast's body.
//
// Returns:
//   - toast.Stack: the toasts.
func boardToast(title, body string) toast.Stack {
	var stack toast.Stack

	stack.Push(toast.Info, title, body)

	return stack
}

// boardFavoriteAlbums returns the local files' favorite albums as Favorites only lists them, newest
// first, each with its track count and length.
func boardFavoriteAlbums() []sources.Album {
	order := []string{
		"In Rainbows", "Mezzanine", "Selected Ambient Works 85–92", "Music Has the Right to Children", "Blue Lines",
		"Ágætis byrjun", "Vespertine", "Loveless", "Kind of Blue", "Dummy", "Moon Safari", "Untrue",
	}

	all := designtest.BoardAlbums()
	albums := make([]sources.Album, 0, len(order))

	for _, title := range order {
		at := slices.IndexFunc(all, func(album sources.Album) bool { return album.Title == title })
		albums = append(albums, all[at])
	}

	return albums
}

// favoriteRadioView returns the Radio view the favorites board shows: the Radio board's stations
// with SomaFM Groove Salad, NTS Radio 1 and FIP favorites, listed first, and the cursor on NTS
// Radio 1.
//
// Parameters:
//   - t: the test.
//   - st: the playback state the view observes.
//
// Returns:
//   - *radio.State: the view.
func favoriteRadioView(t *testing.T, st *playback.State) *radio.State {
	t.Helper()

	listed := radioBoardStations()
	for i := range listed {
		listed[i].Favorite = slices.Contains([]string{"SomaFM · Groove Salad", "NTS Radio 1", "FIP"}, listed[i].Name)
	}

	sortFavoritesFirst(listed)
	require.True(t, listed[1].Favorite)

	return radioViewOf(t, st, listed, 1)
}

// favoritesDetail returns a detail of gofi's own lists, loaded from a message, as the Playlists
// boards show it.
//
// Parameters:
//   - t: the test.
//   - row: the list's row.
//   - msg: the list's rows.
//   - cursor: the row under the cursor.
//
// Returns:
//   - *playlistDetail: the detail.
func favoritesDetail(t *testing.T, row *sources.Album, msg *playlistTracksMsg, cursor int) *playlistDetail {
	t.Helper()

	detail := newPlaylistDetail(row, mocks.NewMockControls(t), nil)
	detail.list.Resize(panelHeight(36))

	require.True(t, detail.land(msg))
	require.True(t, detail.list.Loaded)

	detail.list.Pos.Cursor = cursor

	return detail
}

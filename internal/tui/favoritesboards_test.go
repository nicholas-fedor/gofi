// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Copy of the favorites' toasts, as the favorites toasts legend words them.
const (
	// toastFavoredTitle reports a favorite marked.
	toastFavoredTitle = "Added to favorites"
	// toastUnfavoredTitle reports a favorite unmarked.
	toastUnfavoredTitle = "Removed from favorites"
)

// favoritesBoard sets up the TUI state of the boards that mark favorites:
//   - the Tracks board with six favorite tracks and the toast of Reckoner just marked.
//   - the Albums board listing the local files' twelve favorite albums alone, with the cursor on
//     Blue Lines.
//   - the Artists board with six favorite artists, two of Massive Attack's albums and two of
//     Mezzanine's tracks.
//   - the album detail board of Mezzanine, a favorite with three of its tracks, under the toast of
//     Man Next Door just unmarked.
//   - the album detail board with the Add to playlist menu open under Man Next Door.
//   - the Radio board with three favorite stations listed first and the cursor on NTS Radio 1.
//
// Each board plays a favorite, which the player marks. Another helper sets up the Playlists boards
// of gofi's own lists.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func favoritesBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	switch board {
	case "tracks-120x36-favorites":
		vw.tab = panelview.TabTracks
		vw.views.Tracks = boardTrackView(t)
		vw.lineup = tracksLineup()
		markTracks(vw, slices.Collect(vw.views.Tracks.Tracks()), "Glory Box", "Midnight in a Perfect World", "Reckoner",
			"Unfinished Sympathy", "Svefn-g-englar", "Only Shallow")
		vw.toasts = boardToast(toastFavoredTitle, "Reckoner · Radiohead")
	case "albums-120x36-favorites":
		albums := boardFavoriteAlbums()
		files := &library.AlbumsBrowser{Listing: albums, Total: len(albums), Counted: true}
		vw.views.Albums = boardAlbumsView(t, source.LocalKey, localName, index.AlbumSorts(), files, layout.FullMinWidth, 36)

		settleAlbums(t, vw.views.Albums, vw.views.Albums.ListFavorites())
		settleAlbums(t, vw.views.Albums, clickAlbums(t, vw.views.Albums, albumsview.RowZone{Index: 4}))

		for i := range albums {
			vw.marks.Set(favorites.AlbumKey(&albums[i]), true)
		}
	case "artists-120x36-favorites":
		vw.tab = panelview.TabArtists
		vw.views.Artists, _, _ = artistsBoardState(t)
		vw.lineup = browsedArtistsLineup()
		markArtistsBoard(vw)
	case "album-detail-120x36-favorites", "album-detail-120x36-add-to-playlist":
		vw.views.Albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.views.Albums = detailBoardState(t)
		detailFavoritesBoard(vw, board)
	case "radio-120x36-favorites":
		st := radiotest.ScreenPlayback()
		vw.tab = panelview.TabRadio
		vw.views.Radio = favoriteRadioView(t, &st)
	default:
		return false
	}

	markPlaying(t, vw, stateFor(board+".txt"))

	return true
}

// detailFavoritesBoard sets up Mezzanine's detail of the album detail boards that mark favorites.
// One board has the album and Angel, Teardrop and Group Four marked, with Man Next Door just
// unmarked. The other has the Add to playlist menu open on gofi's own playlists.
//
// Parameters:
//   - vw: the state to set up, which shows Mezzanine's detail.
//   - board: the board's name.
func detailFavoritesBoard(vw *boardState, board string) {
	if board == "album-detail-120x36-add-to-playlist" {
		track := detailTrack(vw)

		vw.views.AddTo = addto.New(addto.Deps{
			Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
		})
		vw.views.AddTo.Show(&addto.ListedMsg{
			Err:     nil,
			Request: addto.AddRequest{Load: nil, Title: track.Title, Artist: track.Artist, Album: false},
			Names:   []string{"Late Night", "Road Trip 2026", "Sunday Morning", "Bristol Sound"},
		})

		return
	}

	album := library.DetailAlbum()

	vw.marks.Set(favorites.AlbumKey(&album), true)
	markTracks(vw, library.DetailTracks(), "Angel", "Teardrop", "Group Four")
	vw.toasts = boardToast(toastUnfavoredTitle, "Man Next Door · Massive Attack")
}

// markArtistsBoard marks the favorites of the Artists favorites board:
//   - Aphex Twin, Björk, Boards of Canada, Massive Attack, Radiohead and Sigur Rós.
//   - Blue Lines and Mezzanine among Massive Attack's albums.
//   - Teardrop and Group Four among Mezzanine's tracks.
//
// Parameters:
//   - vw: the state, whose Artists view lists the board's rows.
func markArtistsBoard(vw *boardState) {
	artists := []string{"Aphex Twin", "Björk", "Boards of Canada", "Massive Attack", "Radiohead", "Sigur Rós"}

	for artist := range vw.views.Artists.Artists() {
		if slices.Contains(artists, artist.Name) {
			vw.marks.Set(favorites.ArtistKey(&artist), true)
		}
	}

	for album := range vw.views.Artists.Albums() {
		if album.Title == "Blue Lines" || album.Title == "Mezzanine" {
			vw.marks.Set(favorites.AlbumKey(&album), true)
		}
	}

	markTracks(vw, slices.Collect(vw.views.Artists.Tracks()), "Teardrop", "Group Four")
}

// markTracks marks the tracks of a listing with the titles given as favorites.
//
// Parameters:
//   - vw: the state whose marks to set.
//   - tracks: the listing.
//   - titles: the titles of the favorites.
func markTracks(vw *boardState, tracks []catalog.Track, titles ...string) {
	for i := range tracks {
		if slices.Contains(titles, tracks[i].Title) {
			vw.marks.Set(favorites.TrackKey(tracks[i].Source, tracks[i].Ref), true)
		}
	}
}

// markPlaying marks a board's current item, a favorite, as the player shows it.
//
// Parameters:
//   - t: the test.
//   - vw: the state whose marks to set.
//   - st: the board's playback state.
func markPlaying(t *testing.T, vw *boardState, st playback.State) {
	t.Helper()

	if cmd := vw.marks.AskPlaying(designtest.FavoritesOf(&st), &st, ask.Under(t.Context())); cmd != nil {
		vw.marks.Update(cmd())
	}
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

	stack.Push(ask.Info, title, body)

	return stack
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

// favoriteRadioView returns the Radio view the favorites board shows: the Radio board's stations,
// with SomaFM Groove Salad, NTS Radio 1 and FIP as favorites listed first. The cursor is on NTS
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

	lister := radioBoardLister()
	for i := range lister.stations {
		if slices.Contains([]string{"SomaFM · Groove Salad", "NTS Radio 1", "FIP"}, lister.stations[i].Name) {
			lister.favorites[lister.stations[i].ID] = true
		}
	}

	return radioViewOf(t, st, lister, nil, 1)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"slices"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favoritesBoard sets up the TUI state of these boards, each of which plays a favorite that the
// player marks:
//   - the album detail board with the Add to playlist menu open under Man Next Door.
//   - the Radio board with three favorite stations listed first and the cursor on NTS Radio 1.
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
	case "album-detail-120x36-add-to-playlist":
		vw.views.Albums = localBoardAlbums(t, layout.FullMinWidth, 36)
		vw.views.Albums = detailBoardState(t)
		detailFavoritesBoard(vw)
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

// detailFavoritesBoard opens the Add to playlist menu over Mezzanine's detail on gofi's own
// playlists, as the add to playlist board shows it.
//
// Parameters:
//   - vw: the state to set up, which shows Mezzanine's detail.
func detailFavoritesBoard(vw *boardState) {
	track := detailTrack(vw)

	vw.views.AddTo = addto.New(addto.Deps{
		Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
	})
	vw.views.AddTo.Show(&addto.ListedMsg{
		Err:     nil,
		Request: addto.AddRequest{Load: nil, Title: track.Title, Artist: track.Artist, Album: false},
		Names:   []string{"Late Night", "Road Trip 2026", "Sunday Morning", "Bristol Sound"},
	})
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

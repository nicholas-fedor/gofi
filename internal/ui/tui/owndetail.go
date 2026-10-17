// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Key lines of the details of gofi's own lists, from the Favorites and gofi playlist boards.
const (
	// favoritesHint names the keys of the Favorites detail.
	favoritesHint = "x remove" + style.Separator + detailBackHint
	// ownPlaylistHint names the keys of the detail of one of the user's own playlists.
	ownPlaylistHint = "e rename" + style.Separator + "x remove" + style.Separator + "J/K move" + style.Separator +
		"X delete" + style.Separator + detailBackHint
	// noFavoritesCopy is the one row of Favorites while nothing is a favorite. No board shows it.
	noFavoritesCopy = "No favorites yet"
)

// builtin returns which of gofi's built-in lists the detail shows.
//
// Returns:
//   - string: favoritesRef, recentRef, or "" for any other album or playlist.
func (s *albumDetailState) builtin() string {
	if s.playlist && s.album.Source == sources.PlaylistsKey && builtIn(s.album.Ref) {
		return s.album.Ref
	}

	return ""
}

// own reports whether the detail shows one of the user's own playlists, which its keys edit.
//
// Returns:
//   - bool: whether it does.
func (s *albumDetailState) own() bool {
	return s.playlist && s.album.Source == sources.PlaylistsKey && !builtIn(s.album.Ref)
}

// sourced reports whether the detail's rows name their sources, as the rows of gofi's own lists
// do, which play under their own sources.
//
// Returns:
//   - bool: whether a Source column shows.
func (s *albumDetailState) sourced() bool {
	return s.entries != nil || s.builtin() != ""
}

// marked reports whether the track at a place shows the favorite's mark, which no row of
// Favorites or Recently played shows.
//
// Parameters:
//   - at: the track's place.
//   - marks: which tracks are favorites.
//
// Returns:
//   - bool: whether the track is a favorite to mark.
func (s *albumDetailState) marked(at int, marks *favoriteMarks) bool {
	return s.builtin() == "" && at < len(s.tracks) && marks.track(&s.tracks[at])
}

// numbers returns what the # column shows for each track: the numbers detailNumbers gives an
// album's or a playlist's tracks, or the icon of each row's kind in Favorites and Recently played,
// as the sidebar shows the views of those kinds.
//
// Returns:
//   - []string: one per track.
func (s *albumDetailState) numbers() []string {
	switch s.builtin() {
	case favoritesRef:
		icons := make([]string, 0, len(s.favorites))
		for i := range s.favorites {
			icons = append(icons, kindIcon(s.favorites[i].Kind))
		}

		return icons
	case recentRef:
		icons := make([]string, 0, len(s.plays.plays))
		for i := range s.plays.plays {
			icons = append(icons, playIcon(s.plays.plays[i].Source))
		}

		return icons
	default:
		return detailNumbers(s.tracks)
	}
}

// detailHint returns the keys the title row of a detail names at its right edge: the keys of
// Favorites, or of one of the user's own playlists, or the way back alone.
//
// Parameters:
//   - detail: the view's state.
//
// Returns:
//   - string: the key line, which ends with detailBackHint.
func detailHint(detail *albumDetailState) string {
	switch {
	case detail.builtin() == favoritesRef:
		return favoritesHint
	case detail.own():
		return ownPlaylistHint
	default:
		return detailBackHint
	}
}

// drawDetailTitle draws the title of a detail, followed by the favorite's mark a space after it
// in the accent for an album that is a favorite.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the title's first column.
//   - row: the title's row.
//   - width: the most cells the title and its mark take.
//   - detail: the view's state.
//   - marks: whether the album is a favorite.
//   - pal: the styles to draw with.
func drawDetailTitle(
	cv *canvas.Canvas, col, row, width int, detail *albumDetailState, marks *favoriteMarks, pal *style.Palette,
) {
	if detail.playlist || !marks.is(albumMark(&detail.album)) {
		cv.Text(col, row, canvas.Fit(detail.album.Title, width), pal.Title, -1)

		return
	}

	written := cv.Text(col, row, canvas.Fit(detail.album.Title, width-layout.Margin), pal.Title, -1)
	cv.Text(col+written+1, row, style.GlyphFavorite, pal.Accent, 1)
}

// builtinItem returns the queue item of the row of Favorites or Recently played at a place, for a
// row of a track that can still play, naming the list as where it was queued from.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - playback.Item: the item.
//   - bool: whether the row is a track that can play.
func (s *albumDetailState) builtinItem(at int) (playback.Item, bool) {
	if !s.builtinPlays(at) {
		return playback.Item{}, false
	}

	item := s.tracks[at].Item()

	item.From = playlistOrigin(&s.album)

	return item, true
}

// builtinPlays reports whether the row of Favorites or Recently played at a place is a track that
// can still play.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - bool: whether it is.
func (s *albumDetailState) builtinPlays(at int) bool {
	if at < 0 || at >= len(s.tracks) {
		return false
	}

	switch s.builtin() {
	case favoritesRef:
		return at < len(s.favorites) && s.favorites[at].Kind == favorites.KindTrack &&
			s.favorites[at].Availability == playlists.Available
	case recentRef:
		return s.playPlays(at)
	default:
		return false
	}
}

// playPlays reports whether the play of Recently played at a place is of a track that can still
// play.
//
// Parameters:
//   - at: the play's place.
//
// Returns:
//   - bool: whether it is.
func (s *albumDetailState) playPlays(at int) bool {
	if at >= len(s.plays.plays) || at >= len(s.plays.found) {
		return false
	}

	return s.plays.plays[at].Source != sources.RadioKey && s.plays.found[at] == playlists.Available
}

// builtinStart returns the queue items that play Favorites or Recently played from a row: the
// tracks that can still play, in order, and where the one at the row, or the first after it that
// can play, sits among them.
//
// Parameters:
//   - at: the row to play from.
//
// Returns:
//   - []playback.Item: the items.
//   - int: the index of the item to play first, len(items) when no track from the row on can play.
func (s *albumDetailState) builtinStart(at int) ([]playback.Item, int) {
	items := make([]playback.Item, 0, len(s.tracks))
	start := -1

	for i := range s.tracks {
		item, ok := s.builtinItem(i)
		if !ok {
			continue
		}

		if i >= at && start < 0 {
			start = len(items)
		}

		items = append(items, item)
	}

	if start < 0 {
		start = len(items)
	}

	return items, start
}

// builtinEmptyCopy returns the one row of Favorites or Recently played while it holds nothing.
//
// Parameters:
//   - detail: the view's state, which shows one of them.
//
// Returns:
//   - string: noFavoritesCopy or noPlaysCopy.
func builtinEmptyCopy(detail *albumDetailState) string {
	if detail.builtin() == recentRef {
		return noPlaysCopy
	}

	return noFavoritesCopy
}

// queued returns the current queue item as the queue holds it, with a station's name in its
// title rather than what its stream says is on air.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - playback.Item: the item, or the zero item while nothing is current.
func queued(st *playback.State) playback.Item {
	at := st.Index()
	if at < 0 {
		return playback.Item{}
	}

	return st.Queue[at].Item
}

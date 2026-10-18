// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// Key lines of the details of gofi's own lists, from the Favorites and gofi playlist boards.
const (
	// favoritesHint names the keys of the Favorites detail.
	favoritesHint = "x remove" + style.Separator + albumdetail.BackHint
	// ownPlaylistHint names the keys of the detail of one of the user's own playlists.
	ownPlaylistHint = "e rename" + style.Separator + "x remove" + style.Separator + "J/K move" + style.Separator +
		"X delete" + style.Separator + albumdetail.BackHint
	// noFavoritesCopy is the one row of Favorites while nothing is a favorite. No board shows it.
	noFavoritesCopy = "No favorites yet"
)

// builtin returns which of gofi's built-in lists the detail shows.
//
// Returns:
//   - string: favoritesRef, recentRef, or "" for any other playlist.
func (s *playlistDetail) builtin() string {
	if s.album.Source == sources.PlaylistsKey && builtIn(s.album.Ref) {
		return s.album.Ref
	}

	return ""
}

// own reports whether the detail shows one of the user's own playlists, which its keys edit.
//
// Returns:
//   - bool: whether it does.
func (s *playlistDetail) own() bool {
	return s.album.Source == sources.PlaylistsKey && !builtIn(s.album.Ref)
}

// sourced reports whether the detail's rows name their sources, as the rows of gofi's own lists
// do, which play under their own sources.
//
// Returns:
//   - bool: whether a Source column shows.
func (s *playlistDetail) sourced() bool {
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
func (s *playlistDetail) marked(at int, marks *favoriteMarks) bool {
	return s.builtin() == "" && at < len(s.list.Tracks) && marks.track(&s.list.Tracks[at])
}

// numbers returns what the # column shows for each track: the numbers [format.TrackNumbers] gives a
// playlist's tracks, or the icon of each row's kind in Favorites and Recently played, as the
// sidebar shows the views of those kinds.
//
// Returns:
//   - []string: one per track.
func (s *playlistDetail) numbers() []string {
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
		return format.TrackNumbers(s.list.Tracks)
	}
}

// detailHint returns the keys the title row of a detail names at its right edge: the keys of
// Favorites, or of one of the user's own playlists, or the way back alone.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the key line, which ends with [albumdetail.BackHint].
func detailHint(detail *playlistDetail) string {
	switch {
	case detail.builtin() == favoritesRef:
		return favoritesHint
	case detail.own():
		return ownPlaylistHint
	default:
		return albumdetail.BackHint
	}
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
func (s *playlistDetail) builtinItem(at int) (playback.Item, bool) {
	if !s.builtinPlays(at) {
		return playback.Item{}, false
	}

	item := s.list.Tracks[at].Item()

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
func (s *playlistDetail) builtinPlays(at int) bool {
	if at < 0 || at >= len(s.list.Tracks) {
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
func (s *playlistDetail) playPlays(at int) bool {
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
func (s *playlistDetail) builtinStart(at int) ([]playback.Item, int) {
	items := make([]playback.Item, 0, len(s.list.Tracks))
	start := -1

	for i := range s.list.Tracks {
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
//   - detail: the detail's state, which shows one of them.
//
// Returns:
//   - string: noFavoritesCopy or noPlaysCopy.
func builtinEmptyCopy(detail *playlistDetail) string {
	if detail.builtin() == recentRef {
		return noPlaysCopy
	}

	return noFavoritesCopy
}

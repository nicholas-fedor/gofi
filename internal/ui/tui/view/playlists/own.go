// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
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
)

// builtin returns which of gofi's built-in lists the detail shows.
//
// Returns:
//   - string: [library.FavoritesRef], [library.RecentRef], or "" for any other playlist.
func (s *detail) builtin() string {
	if s.album.Source == source.PlaylistsKey && library.BuiltIn(s.album.Ref) {
		return s.album.Ref
	}

	return ""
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
func (s *detail) builtinItem(at int) (playback.Item, bool) {
	if !s.builtinPlays(at) {
		return playback.Item{}, false
	}

	item := playback.ItemOf(s.list.Tracks[at])

	item.From = originOf(&s.album)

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
func (s *detail) builtinPlays(at int) bool {
	if at < 0 || at >= len(s.list.Tracks) {
		return false
	}

	switch s.builtin() {
	case library.FavoritesRef:
		return at < len(s.favorites) && s.favorites[at].Kind == favorites.KindTrack &&
			s.favorites[at].Availability == availability.Available
	case library.RecentRef:
		return s.playPlays(at)
	default:
		return false
	}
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
func (s *detail) builtinStart(at int) ([]playback.Item, int) {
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

// marked reports whether the track at a place shows the favorite's mark, which no row of
// Favorites or Recently played shows.
//
// Parameters:
//   - at: the track's place.
//   - favs: which tracks are favorites.
//
// Returns:
//   - bool: whether the track is a favorite to mark.
func (s *detail) marked(at int, favs Favorites) bool {
	return s.builtin() == "" && at < len(s.list.Tracks) && favs.Track(&s.list.Tracks[at])
}

// numbers returns what the # column shows for each track: the numbers [caption.TrackNumbers]
// gives a playlist's tracks, or the icon of each row's kind in Favorites and Recently played, as
// the sidebar shows the views of those kinds.
//
// Returns:
//   - []string: one per track.
func (s *detail) numbers() []string {
	switch s.builtin() {
	case library.FavoritesRef:
		icons := make([]string, 0, len(s.favorites))
		for i := range s.favorites {
			icons = append(icons, kindIcon(s.favorites[i].Kind))
		}

		return icons
	case library.RecentRef:
		icons := make([]string, 0, len(s.plays.Plays))
		for i := range s.plays.Plays {
			icons = append(icons, playIcon(s.plays.Plays[i].Source))
		}

		return icons
	default:
		return caption.TrackNumbers(s.list.Tracks)
	}
}

// own reports whether the detail shows one of the user's own playlists, which its keys edit.
//
// Returns:
//   - bool: whether it does.
func (s *detail) own() bool {
	return s.album.Source == source.PlaylistsKey && !library.BuiltIn(s.album.Ref)
}

// playPlays reports whether the play of Recently played at a place is of a track that can still
// play.
//
// Parameters:
//   - at: the play's place.
//
// Returns:
//   - bool: whether it is.
func (s *detail) playPlays(at int) bool {
	if at >= len(s.plays.Plays) || at >= len(s.plays.Found) {
		return false
	}

	return s.plays.Plays[at].Source != source.RadioKey && s.plays.Found[at] == availability.Available
}

// sourced reports whether the detail's rows name their sources, as the rows of gofi's own lists
// do, which play under their own sources.
//
// Returns:
//   - bool: whether a Source column shows.
func (s *detail) sourced() bool {
	return s.entries != nil || s.builtin() != ""
}

// detailHint returns the keys the title row of a detail names at its right edge: the keys of
// Favorites, or of one of the user's own playlists, or the way back alone.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the key line, which ends with [albumdetail.BackHint].
func detailHint(detail *detail) string {
	switch {
	case detail.builtin() == library.FavoritesRef:
		return favoritesHint
	case detail.own():
		return ownPlaylistHint
	default:
		return albumdetail.BackHint
	}
}

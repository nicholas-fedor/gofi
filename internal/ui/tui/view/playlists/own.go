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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Key lines of the details of gofi's own lists, from the Favorites and gofi playlist boards.
const (
	// favoritesHint names the keys of the Favorites detail.
	favoritesHint = "x remove" + style.Separator + detail.BackHint
	// ownPlaylistHint names the keys of the detail of one of the user's own playlists.
	ownPlaylistHint = "e rename" + style.Separator + "x remove" + style.Separator + "J/K move" + style.Separator +
		"X delete" + style.Separator + detail.BackHint
)

// builtin returns which of gofi's built-in lists the detail shows.
//
// Returns:
//   - string: [library.FavoritesRef], [library.RecentRef], or "" for any other playlist.
func (s *openPlaylist) builtin() string {
	if s.album.Source == source.PlaylistsKey && library.BuiltIn(s.album.Ref) {
		return s.album.Ref
	}

	return ""
}

// builtinItem returns the queue item of the row of Favorites or Recently played at a place, for a
// row of a track that can still play. The item names the list as where it was queued from.
//
// Parameters:
//   - at: the row's place.
//
// Returns:
//   - playback.Item: the item.
//   - bool: whether the row is a track that can play.
func (s *openPlaylist) builtinItem(at int) (playback.Item, bool) {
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
func (s *openPlaylist) builtinPlays(at int) bool {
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

// marked reports whether the track at a place shows the favorite's mark, which no row of
// Favorites or Recently played shows.
//
// Parameters:
//   - at: the track's place.
//   - favs: which tracks are favorites.
//
// Returns:
//   - bool: whether the track is a favorite to mark.
func (s *openPlaylist) marked(at int, favs view.Marks) bool {
	return s.builtin() == "" && at < len(s.list.Tracks) && favs.Track(&s.list.Tracks[at])
}

// numbers returns what the # column shows for each track. A playlist's tracks show the numbers
// [caption.TrackNumbers] gives them. Favorites and Recently played show the icon of each row's
// kind, as the sidebar shows the views of those kinds.
//
// Returns:
//   - []string: one per track.
func (s *openPlaylist) numbers() []string {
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
func (s *openPlaylist) own() bool {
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
func (s *openPlaylist) playPlays(at int) bool {
	if at >= len(s.plays.Plays) || at >= len(s.plays.Found) {
		return false
	}

	return s.plays.Plays[at].Source != source.RadioKey && s.plays.Found[at] == availability.Available
}

// sourced reports whether the detail's rows name their sources, as the rows of gofi's own lists
// do. Those rows play under their own sources.
//
// Returns:
//   - bool: whether a Source column shows.
func (s *openPlaylist) sourced() bool {
	return s.entries != nil || s.builtin() != ""
}

// detailHint returns the keys the title row of a detail names at its right edge: the keys of
// Favorites, or of one of the user's own playlists, or the way back alone.
//
// Parameters:
//   - open: the detail's state.
//
// Returns:
//   - string: the key line, which ends with [detail.BackHint].
func detailHint(open *openPlaylist) string {
	switch {
	case open.builtin() == library.FavoritesRef:
		return favoritesHint
	case open.own():
		return ownPlaylistHint
	default:
		return detail.BackHint
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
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
//   - queue.Item: the item.
//   - bool: whether the row is a track that can play.
func (s *openPlaylist) builtinItem(at int) (queue.Item, bool) {
	if !s.builtinPlays(at) {
		return queue.Item{}, false
	}

	item := queue.ItemOf(s.list.Tracks[at])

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
func (s *openPlaylist) marked(at int, favs panel.Marks) bool {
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

// loadBuiltin returns the command that loads Favorites or Recently played for its detail. It
// loads every favorite or every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lists: gofi's own lists.
//   - playlist: the list's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg with the favorites or the plays.
func loadBuiltin(ctx context.Context, gen uint64, lists Builtins, playlist *catalog.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		var err error

		if ref == library.FavoritesRef {
			msg.favorites, err = lists.Favorites(ctx)
			for i := range msg.favorites {
				msg.tracks = append(msg.tracks, msg.favorites[i].AsTrack())
			}
		} else {
			msg.plays, err = lists.Recent(ctx)
			for i := range msg.plays.Plays {
				msg.tracks = append(msg.tracks, library.PlayTrack(&msg.plays.Plays[i]))
			}
		}

		if err != nil {
			failed := emptyTracks(key, ref, gen)

			failed.err = err

			return failed
		}

		return msg
	}
}

// builtinRow returns the row of Favorites or Recently played at a place: its icon, title, artist,
// source and length or when it played. The row is dimmed throughout when it can no longer play.
//
// Parameters:
//   - open: the detail's state, which shows one of them.
//   - at: the row's place.
//   - number: what the # column shows.
//   - raw: the current queue item, without a station's stream title in its title, or the zero
//     item.
//
// Returns:
//   - table.Row: the row.
func builtinRow(open *openPlaylist, at int, number string, raw *queue.Item) table.Row {
	track := &open.list.Tracks[at]
	row := table.Row{
		Cells:   []string{number, track.Title, track.Artist, detailOrigin(open, at), ""},
		Note:    nil,
		Playing: false, Pending: false, Favorite: false, Failed: false,
	}

	switch {
	case open.builtin() == library.FavoritesRef && at < len(open.favorites):
		fav := &open.favorites[at]

		row.Cells[len(row.Cells)-1] = favoriteLength(fav)
		row.Pending = fav.Availability != availability.Available
		row.Playing = favoritePlays(fav, raw)
	case at < len(open.plays.Plays):
		play := &open.plays.Plays[at]

		row.Cells[len(row.Cells)-1] = format.PlayedAgo(play.Started, open.now())
		row.Pending = at < len(open.plays.Found) && open.plays.Found[at] != availability.Available
		row.Playing = at == 0 && raw.Source == play.Source &&
			(raw.Ref == play.Ref || stations.PlaysNamed(raw, play.Title))
	default:
		// The row's list has not loaded with it.
	}

	return row
}

// builtinMeta returns the meta row of Favorites or Recently played: the favorites of each kind,
// as in 128 tracks · 12 albums, or the plays, as in 1,204 plays.
//
// Parameters:
//   - open: the detail's state.
//
// Returns:
//   - string: the meta row, or "" while nothing has loaded.
func builtinMeta(open *openPlaylist) string {
	if !open.list.Loaded {
		return ""
	}

	if open.builtin() == library.RecentRef {
		return format.Plural(len(open.plays.Plays), playsNoun)
	}

	parts := make([]string, 0, len(favorites.Kinds()))

	for _, kind := range favorites.Kinds() {
		count := 0

		for i := range open.favorites {
			if open.favorites[i].Kind == kind {
				count++
			}
		}

		if count > 0 {
			parts = append(parts, format.Plural(count, kind.String()))
		}
	}

	return strings.Join(parts, detail.MetaSeparator)
}

// builtinEmptyCopy returns the one row of Favorites or Recently played while it holds nothing.
//
// Parameters:
//   - open: the detail's state, which shows one of them.
//
// Returns:
//   - string: No favorites yet or No plays yet.
func builtinEmptyCopy(open *openPlaylist) string {
	if open.builtin() == library.RecentRef {
		return noPlaysCopy
	}

	return noFavoritesCopy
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

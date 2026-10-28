// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// loadBuiltin returns the command that loads Favorites or Recently played for its detail: every
// favorite, newest first, or every play, newest first, each with whether it can still play.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lists: gofi's own lists.
//   - playlist: the list's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg with the favorites or the plays.
func loadBuiltin(ctx context.Context, gen uint64, lists Builtins, playlist *media.Album) tea.Cmd {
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
// source and length or when it played, dimmed throughout when it can no longer play.
//
// Parameters:
//   - detail: the detail's state, which shows one of them.
//   - at: the row's place.
//   - number: what the # column shows.
//   - raw: the current queue item, without a station's stream title in its title, or the zero
//     item.
//
// Returns:
//   - table.Row: the row.
func builtinRow(detail *detail, at int, number string, raw *playback.Item) table.Row {
	track := &detail.list.Tracks[at]
	row := table.Row{
		Cells:   []string{number, track.Title, track.Artist, detailOrigin(detail, at), ""},
		Note:    nil,
		Playing: false, Pending: false, Favorite: false,
	}

	switch {
	case detail.builtin() == library.FavoritesRef && at < len(detail.favorites):
		fav := &detail.favorites[at]

		row.Cells[len(row.Cells)-1] = favoriteLength(fav)
		row.Pending = fav.Availability != availability.Available
		row.Playing = favoritePlays(fav, raw)
	case at < len(detail.plays.Plays):
		play := &detail.plays.Plays[at]

		row.Cells[len(row.Cells)-1] = format.PlayedAgo(play.Started, detail.now())
		row.Pending = at < len(detail.plays.Found) && detail.plays.Found[at] != availability.Available
		row.Playing = at == 0 && raw.Source == play.Source &&
			(raw.Ref == play.Ref || (play.Source == source.RadioKey && raw.Title == play.Title))
	default:
		// The row's list has not loaded with it.
	}

	return row
}

// builtinMeta returns the meta row of Favorites or Recently played: the favorites of each kind,
// as in 128 tracks · 12 albums, or the plays, as in 1,204 plays.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the meta row, or "" while nothing has loaded.
func builtinMeta(detail *detail) string {
	if !detail.list.Loaded {
		return ""
	}

	if detail.builtin() == library.RecentRef {
		return format.Plural(len(detail.plays.Plays), playsNoun)
	}

	parts := make([]string, 0, len(favorites.Kinds()))

	for _, kind := range favorites.Kinds() {
		count := 0

		for i := range detail.favorites {
			if detail.favorites[i].Kind == kind {
				count++
			}
		}

		if count > 0 {
			parts = append(parts, format.Plural(count, kind.String()))
		}
	}

	return strings.Join(parts, albumdetail.MetaSeparator)
}

// builtinEmptyCopy returns the one row of Favorites or Recently played while it holds nothing.
//
// Parameters:
//   - detail: the detail's state, which shows one of them.
//
// Returns:
//   - string: noFavoritesCopy or noPlaysCopy.
func builtinEmptyCopy(detail *detail) string {
	if detail.builtin() == library.RecentRef {
		return noPlaysCopy
	}

	return noFavoritesCopy
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/stations"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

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
func builtinRow(open *openPlaylist, at int, number string, raw *playback.Item) table.Row {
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

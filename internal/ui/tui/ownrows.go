// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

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
func builtinRow(detail *playlistDetail, at int, number string, raw *playback.Item) table.Row {
	track := &detail.list.Tracks[at]
	row := table.Row{
		Cells:   []string{number, track.Title, track.Artist, detailOrigin(detail, at), ""},
		Note:    nil,
		Playing: false, Pending: false, Favorite: false,
	}

	switch {
	case detail.builtin() == favoritesRef && at < len(detail.favorites):
		fav := &detail.favorites[at]

		row.Cells[len(row.Cells)-1] = favoriteLength(fav)
		row.Pending = fav.Availability != playlists.Available
		row.Playing = favoritePlays(fav, raw)
	case at < len(detail.plays.plays):
		play := &detail.plays.plays[at]

		row.Cells[len(row.Cells)-1] = playedText(play.Started, detail.now())
		row.Pending = at < len(detail.plays.found) && detail.plays.found[at] != playlists.Available
		row.Playing = at == 0 && raw.Source == play.Source &&
			(raw.Ref == play.Ref || (play.Source == sources.RadioKey && raw.Title == play.Title))
	default:
		// The row's list has not loaded with it.
	}

	return row
}

// favoriteLength returns the length a favorite's row shows: a track's as the Tracks view shows
// it, an album's in total minutes as the Albums view does, and nothing for an artist or a
// station.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - string: the length, or "".
func favoriteLength(fav *favorites.Favorite) string {
	switch {
	case fav.Duration <= 0:
		return ""
	case fav.Kind == favorites.KindAlbum:
		return format.AlbumLength(fav.Duration)
	default:
		return format.Length(fav.Duration)
	}
}

// favoritePlays reports whether the current item is a favorite track, or plays a favorite
// station, which a radio item names by its name.
//
// Parameters:
//   - fav: the favorite.
//   - raw: the current queue item, or the zero item.
//
// Returns:
//   - bool: whether the item plays the favorite.
func favoritePlays(fav *favorites.Favorite, raw *playback.Item) bool {
	switch fav.Kind {
	case favorites.KindTrack:
		return raw.Ref != "" && raw.Source == fav.Source && raw.Ref == fav.Ref
	case favorites.KindStation:
		return raw.Source == sources.RadioKey && raw.Title == fav.Title
	case favorites.AnyKind, favorites.KindAlbum, favorites.KindArtist:
		return false
	default:
		return false
	}
}

// favoriteOrigins names the source of each favorite as the Favorites detail shows it: the
// source's name as the sidebar lists it, Internet radio for a station, or why it cannot play.
//
// Parameters:
//   - favs: the favorites.
//   - lineup: the sources as the sidebar lists them.
//
// Returns:
//   - []string: one name per favorite.
func favoriteOrigins(favs []favorites.Favorite, lineup []menuEntry) []string {
	origins := make([]string, 0, len(favs))

	for i := range favs {
		origins = append(origins, originName(favs[i].Availability, favs[i].Source, lineup))
	}

	return origins
}

// playOrigins names the source of each play as the Recently played detail shows it, as
// favoriteOrigins names a favorite's.
//
// Parameters:
//   - plays: the plays.
//   - lineup: the sources as the sidebar lists them.
//
// Returns:
//   - []string: one name per play.
func playOrigins(plays *heardPlays, lineup []menuEntry) []string {
	origins := make([]string, 0, len(plays.plays))

	for i := range plays.plays {
		found := playlists.Available
		if i < len(plays.found) {
			found = plays.found[i]
		}

		origins = append(origins, originName(found, plays.plays[i].Source, lineup))
	}

	return origins
}

// originName names where a row of gofi's own lists plays from: its source's name, or why it
// cannot play, source removed or missing.
//
// Parameters:
//   - found: whether the row can still play.
//   - source: the key of its source.
//   - lineup: the sources as the sidebar lists them.
//
// Returns:
//   - string: the name.
func originName(found playlists.Availability, source string, lineup []menuEntry) string {
	switch found {
	case playlists.Available:
		return nowViewSourceName(lineup, source)
	case playlists.SourceGone, playlists.Missing:
		return found.String()
	default:
		return ""
	}
}

// builtinMeta returns the meta row of Favorites or Recently played: the favorites of each kind,
// as in 128 tracks · 12 albums, or the plays, as in 1,204 plays.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the meta row, or "" while nothing has loaded.
func builtinMeta(detail *playlistDetail) string {
	if !detail.list.Loaded {
		return ""
	}

	if detail.builtin() == recentRef {
		return format.Plural(len(detail.plays.plays), playsNoun)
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

// kindIcon returns the icon of a favorite's kind, as the sidebar shows the view of that kind.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - string: the icon.
func kindIcon(kind favorites.Kind) string {
	switch kind {
	case favorites.KindAlbum:
		return tabAlbums.icon()
	case favorites.KindArtist:
		return tabArtists.icon()
	case favorites.KindStation:
		return tabRadio.icon()
	case favorites.KindTrack, favorites.AnyKind:
		return tabTracks.icon()
	default:
		return tabTracks.icon()
	}
}

// playIcon returns the icon of a play: a station's for a station's play and a track's for any
// other.
//
// Parameters:
//   - source: the key of the play's source.
//
// Returns:
//   - string: the icon.
func playIcon(source string) string {
	if source == sources.RadioKey {
		return tabRadio.icon()
	}

	return tabTracks.icon()
}

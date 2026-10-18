// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// noFavoritesCopy is the one row of Favorites while nothing is a favorite. No board shows it.
const noFavoritesCopy = "No favorites yet"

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

// favoriteOrigins names the source of each favorite as the Favorites detail shows it: the
// source's name as the sidebar lists it, Internet radio for a station, or why it cannot play.
//
// Parameters:
//   - favs: the favorites.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - []string: one name per favorite.
func favoriteOrigins(favs []favorites.Favorite, name func(key string) string) []string {
	origins := make([]string, 0, len(favs))

	for i := range favs {
		origins = append(origins, originName(favs[i].Availability, favs[i].Source, name))
	}

	return origins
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
		return style.IconAlbums
	case favorites.KindArtist:
		return style.IconArtists
	case favorites.KindStation:
		return style.IconRadio
	case favorites.KindTrack, favorites.AnyKind:
		return style.IconTracks
	default:
		return style.IconTracks
	}
}

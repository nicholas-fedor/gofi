// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Key lines of the details the user can change, from the Favorites, gofi playlist and Navidrome
// playlist boards.
const (
	// favoritesHint names the keys of the Favorites detail.
	favoritesHint = "x remove" + style.Separator + detail.BackHint
	// editHint names the keys of the detail of a playlist whose entries the user can change: one of
	// gofi's own, or one its source lets the user change.
	editHint = "e rename" + style.Separator + "x remove" + style.Separator + "J/K move" + style.Separator +
		"X delete" + style.Separator + detail.BackHint
	// renameHint names the keys of the detail of a smart playlist, which its source lets the user
	// rename and delete but fills by its own rules.
	renameHint = "e rename" + style.Separator + "X delete" + style.Separator + detail.BackHint
)

// noFavoritesCopy is the one row of Favorites while nothing is a favorite.
//
// No board shows it.
const noFavoritesCopy = "No favorites yet"

// favoriteNoun counts the rows of Favorites the user picked, in the title of their menu.
const favoriteNoun = "favorite"

// builtin returns which of gofi's built-in lists the detail shows.
//
// Returns:
//   - string: [library.FavoritesRef], [library.RecentRef], or "" for any other playlist.
func (d *Detail) builtin() string {
	if d.playlist.Source == source.PlaylistsKey && library.BuiltIn(d.playlist.Ref) {
		return d.playlist.Ref
	}

	return ""
}

// edits reports whether the detail's keys change the entries of the playlist it shows: one of the
// user's own playlists, while gofi keeps them, or one whose source lets the user change its
// entries.
//
// Returns:
//   - bool: whether they do.
func (d *Detail) edits() bool {
	return (d.own() && d.lib != nil) || (d.editor != nil && d.playlist.EntriesEditable())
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
func (d *Detail) marked(at int, favs view.Marks) bool {
	return d.builtin() == "" && at < len(d.list.Tracks) && favs.Track(&d.list.Tracks[at])
}

// numbers returns what the # column shows for each track.
//
// A playlist's tracks show the numbers [caption.TrackNumbers] gives them. Favorites and Recently
// played show the icon of each row's kind, as the sidebar shows the views of those kinds.
//
// Returns:
//   - []string: one per track.
func (d *Detail) numbers() []string {
	switch d.builtin() {
	case library.FavoritesRef:
		icons := make([]string, 0, len(d.favorites))
		for i := range d.favorites {
			icons = append(icons, kindIcon(d.favorites[i].Kind))
		}

		return icons
	case library.RecentRef:
		icons := make([]string, 0, len(d.plays.Plays))
		for i := range d.plays.Plays {
			icons = append(icons, playIcon(d.plays.Plays[i].Source))
		}

		return icons
	default:
		return caption.TrackNumbers(d.list.Tracks)
	}
}

// renames reports whether the detail's keys rename and delete the playlist it shows: one whose
// entries they change, or a smart playlist whose source lets the user rename and delete it.
//
// Returns:
//   - bool: whether they do.
func (d *Detail) renames() bool {
	return d.edits() || (d.editor != nil && d.playlist.Editable())
}

// own reports whether the detail shows one of the user's own playlists, which its keys edit.
//
// Returns:
//   - bool: whether it does.
func (d *Detail) own() bool {
	return d.playlist.Source == source.PlaylistsKey && !library.BuiltIn(d.playlist.Ref)
}

// sourced reports whether the detail's rows show their sources, as the rows of gofi's own lists do.
//
// Those rows play under their own sources.
//
// Returns:
//   - bool: whether a Source column shows.
func (d *Detail) sourced() bool {
	return d.entries != nil || d.builtin() != ""
}

// builtinRow returns the row of Favorites or Recently played at a place: its icon, title, artist,
// source and length or when it played.
//
// The row is dimmed throughout when it can no longer play.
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
func builtinRow(open *Detail, at int, number string, raw *queue.Item) table.Row {
	track := &open.list.Tracks[at]
	row := table.Row{
		Cells:   []string{number, track.Title, track.Artist, detailOrigin(open, at), ""},
		Tag:     "",
		Note:    nil,
		Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false,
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
func builtinMeta(open *Detail) string {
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
func builtinEmptyCopy(open *Detail) string {
	if open.builtin() == library.RecentRef {
		return noPlaysCopy
	}

	return noFavoritesCopy
}

// detailHint returns the keys the title row of a detail names at its right edge: the keys of
// Favorites, of a playlist the user can change, of a smart playlist, or the way back alone.
//
// Parameters:
//   - open: the detail's state.
//
// Returns:
//   - string: the key line, which ends with [detail.BackHint].
func detailHint(open *Detail) string {
	switch {
	case open.builtin() == library.FavoritesRef:
		return favoritesHint
	case open.own(), open.edits():
		return editHint
	case open.renames():
		return renameHint
	default:
		return detail.BackHint
	}
}

// entryOrigins names the source of each entry of a gofi playlist as its detail shows it.
//
// That is the source's name as the sidebar lists it, or its kind, such as Podcast, for a source the
// sidebar does not list. An entry that cannot play names why: source removed or missing.
//
// Parameters:
//   - entries: the playlist's entries.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - []string: one name per entry.
func entryOrigins(entries []playlists.Entry, name func(key string) string) []string {
	origins := make([]string, 0, len(entries))

	for i := range entries {
		origins = append(origins, originName(entries[i].Availability, entries[i].Item.Source, name))
	}

	return origins
}

// originName names where a row of gofi's own lists plays from, by its source's name.
//
// A row that cannot play names why: source removed or missing.
//
// Parameters:
//   - found: whether the row can still play.
//   - key: the key of its source.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - string: the name.
func originName(found availability.Availability, key string, name func(key string) string) string {
	switch found {
	case availability.Available:
		return name(key)
	case availability.SourceGone, availability.Missing:
		return found.String()
	default:
		return ""
	}
}

// favoriteLength returns the length a favorite's row shows.
//
// A track's length shows as the Tracks view shows it, and an album's in total minutes as the Albums
// view does. An artist or a station shows nothing.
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

// favoritePlays reports whether the current item is a favorite track or plays a favorite station.
//
// A radio item is matched to the station by the station's name.
//
// Parameters:
//   - fav: the favorite.
//   - raw: the current queue item, or the zero item.
//
// Returns:
//   - bool: whether the item plays the favorite.
func favoritePlays(fav *favorites.Favorite, raw *queue.Item) bool {
	switch fav.Kind {
	case favorites.KindTrack:
		track := fav.AsTrack()

		return raw.IsTrack(&track)
	case favorites.KindStation:
		return stations.PlaysNamed(raw, fav.Title)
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

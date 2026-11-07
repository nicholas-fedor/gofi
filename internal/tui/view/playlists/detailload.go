// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Builtins lists the rows of gofi's built-in lists, as [library.Lists] does, which the details of
// Favorites and Recently played show.
type Builtins interface {
	// Favorites returns every favorite, newest first, each with whether it can still play.
	Favorites(ctx context.Context) ([]favorites.Favorite, error)
	// Recent returns every play, newest first, each with whether it can still play.
	Recent(ctx context.Context) (library.Plays, error)
}

// noFavoritesCopy is the one row of Favorites while nothing is a favorite. No board shows it.
const noFavoritesCopy = "No favorites yet"

// landDetail takes in the tracks the detail asked for. An answer for the open playlist and the
// view's generation sets the source's status. Its failure is logged, except for one of gofi's own
// playlists that a command deleted, whose detail closes. The rows of gofi's own lists get the
// names of their sources. Other answers are stale and dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landDetail(msg *tracksMsg) {
	if s.detail == nil || !s.detail.land(msg) {
		return
	}

	if errors.Is(msg.err, playlists.ErrNoPlaylist) {
		s.detail = nil

		return
	}

	s.noted(msg.key, msg.err)

	if msg.err != nil {
		return
	}

	open := s.detail

	switch {
	case open.entries != nil:
		open.origins = entryOrigins(open.entries, s.deps.SourceName)
	case open.builtin() == library.FavoritesRef:
		open.origins = favoriteOrigins(open.favorites, s.deps.SourceName)
	case open.builtin() == library.RecentRef:
		open.origins = playOrigins(&open.plays, s.deps.SourceName)
	default:
		// The other playlists' tracks all play from the playlist's source.
	}
}

// openDetail opens the detail of the playlist under the cursor and asks its source for the
// playlist's tracks, under the view's generation.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when the cursor is on no loaded playlist.
func (s *State) openDetail() tea.Cmd {
	playlist, ok := s.playlists.Focused()
	if !ok {
		return nil
	}

	s.detail = newDetail(&playlist, s.rt)
	s.detail.list.Resize(s.height)

	return s.reloadDetail()
}

// refreshDetail asks again for the rows of the open detail of one of gofi's own lists, under the
// view's generation. It keeps the rows it shows until the answer lands, which keeps the cursor in
// range.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil while no such detail shows.
func (s *State) refreshDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	open.list.Gen = gen

	if lists := s.builtins(&src); lists != nil && library.BuiltIn(open.album.Ref) {
		return loadBuiltin(ctx, gen, lists, &open.album)
	}

	if own := s.own(&src); own != nil {
		return loadEntries(ctx, gen, own, &open.album)
	}

	return nil
}

// reloadDetail asks the view's source for the tracks of its open playlist detail, under the
// view's generation. These are the rows of Favorites or Recently played, or the entries of one of
// gofi's own playlists, each with whether it can still play. For another source, they are its
// tracks. The detail shows its loading row until they land.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg, or nil while no detail shows.
func (s *State) reloadDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	if lists := s.builtins(&src); lists != nil && library.BuiltIn(open.album.Ref) {
		open.start(gen)

		return loadBuiltin(ctx, gen, lists, &open.album)
	}

	if own := s.own(&src); own != nil {
		open.start(gen)

		return loadEntries(ctx, gen, own, &open.album)
	}

	return open.load(ctx, gen, src.Lists.PlaylistTracks)
}

// loadEntries returns the command that loads every entry of one of gofi's own playlists for its
// detail, each with whether it can still play, as [playlists.Library.Entries] reads them.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - lib: gofi's own playlists.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg with the entries.
func loadEntries(ctx context.Context, gen uint64, lib Library, playlist *catalog.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		id, err := library.ParseRef(ref)
		if err == nil {
			var page catalog.Page[playlists.Entry]

			page, err = lib.Entries(ctx, id, catalog.ListQuery{Offset: 0, Limit: 0})
			msg.entries = page.Items
		}

		if err != nil {
			msg.err = fmt.Errorf("load playlist: %w", err)
			msg.entries = nil

			return msg
		}

		msg.tracks = make([]catalog.Track, 0, len(msg.entries))
		for i := range msg.entries {
			msg.tracks = append(msg.tracks, library.Track(&msg.entries[i].Item))
		}

		return msg
	}
}

// entryOrigins names the source of each entry of a gofi playlist as its detail shows it. That is
// the source's name as the sidebar lists it, or its kind, such as Podcast, for a source the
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

// originName names where a row of gofi's own lists plays from: its source's name. A row that
// cannot play names why: source removed or missing.
//
// Parameters:
//   - found: whether the row can still play.
//   - source: the key of its source.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - string: the name.
func originName(found availability.Availability, source string, name func(key string) string) string {
	switch found {
	case availability.Available:
		return name(source)
	case availability.SourceGone, availability.Missing:
		return found.String()
	default:
		return ""
	}
}

// favoriteLength returns the length a favorite's row shows. A track's length shows as the Tracks
// view shows it, and an album's in total minutes as the Albums view does. An artist or a station
// shows nothing.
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

// favoritePlays reports whether the current item is a favorite track or plays a favorite
// station. A radio item names the station by its name.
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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// favoriteAlbums lists the favorite albums of one source, newest first, for Favorites only on
// the Albums tab, each with its track count and length as its source gives its tracks.
type favoriteAlbums struct {
	// lib keeps the favorites.
	lib *favorites.Library
	// browser lists the source's albums, whose tracks count each favorite album's.
	browser sources.Browser
	// key is the key of the source.
	key string
}

// favoriteTracks lists the favorite tracks of one source, newest first, for Favorites only on
// the Tracks view.
type favoriteTracks struct {
	// lib keeps the favorites.
	lib *favorites.Library
	// key is the key of the source.
	key string
}

// The favorites list the albums and the tracks of Favorites only as a source lists its own.
var (
	_ sources.Browser      = favoriteAlbums{lib: nil, browser: nil, key: ""}
	_ sources.TrackBrowser = favoriteTracks{lib: nil, key: ""}
)

// AlbumTracks returns the tracks of one of the source's albums, as the source lists them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the Ref of the album.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the source's failure.
func (f favoriteAlbums) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	tracks, err := f.browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("list album: %w", err)
	}

	return tracks, nil
}

// Albums returns one page of the source's favorite albums, newest first, each with the count and
// the length of its tracks once they load. An album whose tracks do not load keeps what its
// favorite knows of it. The query's artist and order do not apply.
//
// Parameters:
//   - ctx: bounds the queries.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Album]: the albums, with how many favorite albums the source has as the
//     total.
//   - error: the failure to list the favorites.
func (f favoriteAlbums) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	favs, err := favoritesOf(ctx, f.lib, favorites.KindAlbum, f.key)
	if err != nil {
		return sources.Page[sources.Album]{}, err
	}

	page := pageOf(favs, query.Offset, query.Limit)
	rows := make([]sources.Album, 0, len(page))

	for i := range page {
		album := favoriteAlbum(&page[i])

		tracks, tracksErr := f.browser.AlbumTracks(ctx, album.Ref)
		if tracksErr == nil && len(tracks) > 0 {
			var length time.Duration

			for j := range tracks {
				length += tracks[j].Duration
			}

			album.Tracks, album.Duration = len(tracks), max(album.Duration, length)
		}

		rows = append(rows, album)
	}

	return sources.Page[sources.Album]{Items: rows, Total: len(favs)}, nil
}

// Tracks returns one page of the source's favorite tracks, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - query: the page to return.
//
// Returns:
//   - sources.Page[sources.Track]: the tracks, with how many favorite tracks the source has as the
//     total.
//   - error: the failure to list the favorites.
func (f favoriteTracks) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	favs, err := favoritesOf(ctx, f.lib, favorites.KindTrack, f.key)
	if err != nil {
		return sources.Page[sources.Track]{}, err
	}

	page := pageOf(favs, query.Offset, query.Limit)
	rows := make([]sources.Track, 0, len(page))

	for i := range page {
		rows = append(rows, favoriteTrack(&page[i]))
	}

	return sources.Page[sources.Track]{Items: rows, Total: len(favs)}, nil
}

// chooseFavorites lists the active source's favorite albums alone on the Albums tab, from the
// top in a new generation, as a new order does.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the tab lists them already.
func (m *Model) chooseFavorites() tea.Cmd {
	menu := &m.view.sort
	if menu.favoritesOnly(m.view.artist) {
		return nil
	}

	menu.favorites = true

	m.lineup.bump()
	m.showSource()

	return m.loadAlbums()
}

// trackKey handles a key press of the Tracks view: the sort menu key opens its sort menu while
// gofi keeps favorites, and the view takes the other keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) trackKey(key string) tea.Cmd {
	if key == keymap.SortMenu && m.sortAllowed() {
		m.openSort()

		return nil
	}

	cmd, _ := m.view.tracks.key(key)

	return cmd
}

// sortChosen lists the open view as the sort menu's entry at a place says: the Tracks view by its
// order or its favorites alone, or the Albums tab in an order or its favorites alone.
//
// Parameters:
//   - at: the entry's place.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of the new listing, or nil when it stays.
func (m *Model) sortChosen(at int) tea.Cmd {
	menu := &m.view.sort

	switch {
	case m.view.tab == tabTracks && at > 0 && menu.liked:
		return m.view.tracks.listFavorites()
	case m.view.tab == tabTracks:
		return m.view.tracks.listEvery()
	case at < len(menu.orders):
		return m.sortBy(menu.orders[at])
	case menu.liked && !m.view.artist.set():
		return m.chooseFavorites()
	default:
		return nil
	}
}

// sortNames returns the entries of the open sort menu: the Tracks view's, or the Albums tab's.
//
// Returns:
//   - []string: the entries, in order.
func (m *Model) sortNames() []string {
	if m.view.tab == tabTracks {
		return m.view.sort.trackNames()
	}

	return m.view.sort.names(m.view.artist)
}

// listEvery lists every track of the source again, from the top, in place of its favorites.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists every track already.
func (s *trackState) listEvery() tea.Cmd {
	if !s.favorites {
		return nil
	}

	// A listing of no generation is listed again at once, from the source's first track.
	s.favorites, s.gen = false, 0

	return s.open()
}

// listFavorites lists the source's favorite tracks alone, from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when the view lists them already or gofi
//     keeps no favorites.
func (s *trackState) listFavorites() tea.Cmd {
	if s.favorites || s.favs == nil {
		return nil
	}

	s.favorites, s.gen = true, 0

	return s.open()
}

// favoritesOf returns the favorites of a kind from one source, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - lib: the favorites.
//   - kind: the kind.
//   - key: the key of the source.
//
// Returns:
//   - []favorites.Favorite: the favorites.
//   - error: the query failure.
func favoritesOf(
	ctx context.Context, lib *favorites.Library, kind favorites.Kind, key string,
) ([]favorites.Favorite, error) {
	page, err := lib.List(ctx, kind, sources.ListQuery{Offset: 0, Limit: 0})
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	found := make([]favorites.Favorite, 0, len(page.Items))

	for i := range page.Items {
		if page.Items[i].Source == key {
			found = append(found, page.Items[i])
		}
	}

	return found, nil
}

// pageOf returns one page of a listing held whole.
//
// Parameters:
//   - all: the listing.
//   - offset: how many rows come before the page.
//   - limit: the most rows the page holds, or 0 or less for every row from the offset.
//
// Returns:
//   - []T: the page, which shares all's rows.
func pageOf[T any](all []T, offset, limit int) []T {
	start := min(max(offset, 0), len(all))
	end := len(all)

	if limit > 0 {
		end = min(start+limit, end)
	}

	return all[start:end]
}

// favoriteAlbum returns the album a favorite album shows as.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - sources.Album: the album, under the favorite's source and ref.
func favoriteAlbum(fav *favorites.Favorite) sources.Album {
	return sources.Album{
		Added: fav.Added, Source: fav.Source, Ref: fav.Ref, Title: fav.Title, Artist: fav.Artist, Genre: "",
		Year: fav.Year, Tracks: 0, Duration: fav.Duration,
	}
}

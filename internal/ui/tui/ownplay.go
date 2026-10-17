// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// builtinKey handles the keys of Favorites and Recently played that a detail's own keys leave:
// enter on a station plays it, and on Favorites, enter on an album or an artist opens it on its
// source, and x removes the favorite under the cursor at once. Enter on a track plays the list's
// tracks from it, as the detail's own keys do.
//
// Parameters:
//   - detail: the detail, which shows one of them.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (m *Model) builtinKey(detail *albumDetailState, key string) (tea.Cmd, bool) {
	row, ok := detailCursorRow(detail)

	switch {
	case !ok:
		return nil, key == removeKey
	case key == removeKey && row.favorite != nil:
		return m.removeFavorite(*row.favorite), true
	case key != keymap.Enter:
		return nil, false
	case row.kind == favorites.KindStation:
		return m.playStation(&row), true
	case row.kind == favorites.KindAlbum:
		return m.openFavoriteAlbum(row.favorite), true
	case row.kind == favorites.KindArtist:
		return m.openArtist(&sources.Artist{
			Source: row.favorite.Source, Ref: row.favorite.Ref, Name: row.favorite.Title, Albums: 0,
		}), true
	default:
		return nil, false
	}
}

// removeFavorite unmarks a favorite, as the favorite key does on a favorite.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg, or nil while gofi keeps no
//     favorites.
func (m *Model) removeFavorite(fav favorites.Favorite) tea.Cmd {
	lib := m.opts.Favorites
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		_, err := lib.Remove(ctx, fav.Key())
		if err != nil {
			err = fmt.Errorf("remove favorite: %w", err)
		}

		return favoriteToggledMsg{err: err, fav: fav, stream: "", added: false}
	})
}

// playStation plays the station a row of Favorites or Recently played names, found by its ID
// among the stations the user added.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - tea.Cmd: the play, which delivers an errMsg when it fails.
func (m *Model) playStation(row *actionRow) tea.Cmd {
	ref := ""

	switch {
	case row.favorite != nil:
		ref = row.favorite.Ref
	case row.play != nil:
		ref = row.play.Ref
	default:
		return nil
	}

	db, player := m.opts.Store, m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		station, err := stationWithID(ctx, db, ref)
		if err != nil {
			return errMsg{err: err}
		}

		item := stations.Item(station.Name, station.URL, station.Codec, station.Kbps)

		err = player.Play(ctx, []playback.Item{item}, 0)
		if err != nil {
			return errMsg{err: fmt.Errorf("play station: %w", err)}
		}

		return nil
	})
}

// openFavoriteAlbum opens the album detail of a favorite album on its source, which becomes the
// active one, and asks the source for its tracks. The Albums tab lists the source from the top
// under it.
//
// Parameters:
//   - fav: the album's favorite.
//
// Returns:
//   - tea.Cmd: the commands that load the album's tracks and the source's first albums, or nil
//     when the TUI does not list its source.
func (m *Model) openFavoriteAlbum(fav *favorites.Favorite) tea.Cmd {
	if !m.lineup.activate(fav.Source) {
		return nil
	}

	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	m.view.tab = tabAlbums
	m.view.lists.shelf.detail = nil
	m.view.artist = artistFilter{ref: "", name: ""}
	m.showSource()

	album := favoriteAlbum(fav)

	m.view.shelf.detail = newAlbumDetail(&album, m.ctrl, m.call)
	m.view.shelf.detail.resize(panelHeight(m.height))

	return tea.Batch(m.loadDetail(&src), m.loadAlbums())
}

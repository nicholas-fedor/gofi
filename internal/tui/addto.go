// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// menuItemZone is an entry of the Add to playlist menu.
type menuItemZone struct {
	// index is the entry's place in the menu.
	index int
}

// menuBoxZone is the box of the Add to playlist menu, so a click on its border keeps the menu
// open.
type menuBoxZone struct{}

// Copy of the Add to playlist menu's toasts, from the playlist toasts legend.
const (
	// toastAddedPrefix starts the title of the toast for tracks added to a playlist, before its
	// name.
	toastAddedPrefix = "Added to "
	// toastAddFailedTitle reports tracks that could not be added. No board shows it.
	toastAddFailedTitle = "Could not add to playlist"
	// toastNoStationTitle reports that a station goes in no playlist. No board shows it.
	toastNoStationTitle = "Not added"
	// toastNoStationBody says why. No board shows it.
	toastNoStationBody = "Playlists keep no stations"
)

// openAddTo opens the Add to playlist menu for the row under the cursor once gofi's own playlists
// have listed: a track, or an album with all its tracks. A station goes in no playlist, which a
// toast says. An artist and a station Browse found open nothing.
//
// Returns:
//   - tea.Cmd: the listing of the playlists, the toast's timer, or nil.
func (m *Model) openAddTo() tea.Cmd {
	row, ok := m.actionRow()
	if m.opts.Playlists == nil || !ok || row.Found != nil {
		return nil
	}

	if row.Kind == favorites.KindStation {
		return m.view.toasts.Push(ask.Info, toastNoStationTitle, toastNoStationBody)
	}

	request, ok := m.addRequest(&row)
	if !ok {
		return nil
	}

	return m.view.addTo.Ask(request)
}

// addToMsg handles the outcomes of the Add to playlist menu. The listing of gofi's own playlists
// opens the menu while no other menu or dialog shows, or a toast says it failed. A toast names an
// add, which also lists gofi's own playlists again.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the toast's timer and the commands that list the playlists again, or nil.
//   - bool: whether the message was the menu's.
func (m *Model) addToMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case playlistsview.ListedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not list the playlists")

			return m.view.toasts.Push(ask.Error, toastAddFailedTitle, ask.LogBody), true
		}

		if !m.view.menuOpen() && m.view.dialog == nil {
			m.view.addTo.Show(&msg)
		}

		return nil, true
	case playlistsview.AddedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Str("playlist", msg.Name).Msg("could not add to the playlist")

			return m.view.toasts.Push(ask.Error, toastAddFailedTitle, ask.LogBody), true
		}

		added := m.view.toasts.Push(ask.Info, toastAddedPrefix+msg.Name, msg.Body)

		return tea.Batch(added, m.libraryChanged(changes.KindPlaylists)), true
	default:
		return nil, false
	}
}

// addRequest returns what the Add to playlist menu adds for a row: its track, or its album with
// all its tracks, loaded from the album's source.
//
// Parameters:
//   - row: the row under the cursor.
//
// Returns:
//   - playlistsview.AddRequest: the request.
//   - bool: whether the row is a track or an album.
func (m *Model) addRequest(row *panelview.Row) (playlistsview.AddRequest, bool) {
	switch {
	case row.Item != nil:
		return itemRequest(row.Item), true
	case row.Play != nil:
		return itemRequest(new(library.PlayItem(row.Play))), true
	case row.Favorite != nil && row.Kind == favorites.KindTrack:
		return itemRequest(new(queue.ItemOf(row.Favorite.AsTrack()))), true
	case row.Favorite != nil && row.Kind == favorites.KindAlbum:
		return m.albumRequest(row.Favorite.Source, row.Favorite.Ref, row.Favorite.Title)
	case row.Kind == favorites.KindAlbum:
		return m.albumRequest(row.Album.Source, row.Album.Ref, row.Album.Title)
	case row.Kind == favorites.KindTrack:
		return itemRequest(new(queue.ItemOf(row.Track))), true
	default:
		return playlistsview.AddRequest{Load: nil, Title: "", Artist: "", Album: false}, false
	}
}

// albumRequest returns the request that adds an album with all its tracks, loaded from its
// source.
//
// Parameters:
//   - key: the key of the album's source.
//   - ref: the album's Ref.
//   - title: the album's title.
//
// Returns:
//   - playlistsview.AddRequest: the request.
//   - bool: whether the TUI lists the album's source.
func (m *Model) albumRequest(key, ref, title string) (playlistsview.AddRequest, bool) {
	src, ok := m.follower.ByKey(key)
	if !ok || src.Browser == nil {
		return playlistsview.AddRequest{Load: nil, Title: "", Artist: "", Album: false}, false
	}

	browser := src.Browser

	return playlistsview.AddRequest{
		Load:  func(ctx context.Context) ([]queue.Item, error) { return source.AlbumItems(ctx, browser, ref) },
		Title: title, Artist: "", Album: true,
	}, true
}

// itemRequest returns the request that adds one item, which keeps no list it was queued from.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - playlistsview.AddRequest: the request.
func itemRequest(item *queue.Item) playlistsview.AddRequest {
	added := *item

	added.From = catalog.Origin{Source: "", Ref: ""}

	return playlistsview.AddRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return []queue.Item{added}, nil },
		Title: item.Title, Artist: item.Artist, Album: false,
	}
}

// drawAddTo draws the Add to playlist menu over the main panel while it is open, under the row
// under the cursor of the view drawn there.
//
// Parameters:
//   - cv: the canvas to draw on, which the open view has drawn and marked.
//   - area: the main panel, including its border.
//   - vw: the TUI state, which holds the menu.
//   - pal: the styles to draw with.
func drawAddTo(cv *canvas.Canvas, area *layout.Rect, vw *view, pal *style.Palette) {
	playlistsview.DrawAddTo(cv, area, &vw.addTo, &playlistsview.MenuZones{Box: menuBoxZone{}, Item: menuItem}, pal)
}

// menuItem returns the zone of a menu's entry, for the menus to mark their entries with.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's menuItemZone.
func menuItem(index int) any {
	return menuItemZone{index: index}
}

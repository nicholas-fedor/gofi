// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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

// Open opens the menu for a row once gofi's own playlists have listed.
//
// A track opens it, and so does an album with all its tracks. A station goes in no playlist,
// which a toast says. An artist and a station Browse found open nothing, and nothing opens while
// gofi keeps no playlists.
//
// Parameters:
//   - row: the row under the cursor of the view that shows.
//
// Returns:
//   - tea.Cmd: the listing of the playlists, the toast's timer, or nil.
func (m *Menu) Open(row *view.Row) tea.Cmd {
	if m.lib == nil || row.Found != nil {
		return nil
	}

	if row.Kind == favorites.KindStation {
		return m.toasts.Push(ask.Info, toastNoStationTitle, toastNoStationBody)
	}

	request, ok := m.request(row)
	if !ok {
		return nil
	}

	return m.ask(request)
}

// Land handles the outcomes of the menu's listing and adds.
//
// The listing of gofi's own playlists opens the menu while no other menu or dialog shows, or a
// toast says it failed. A toast names an add, which also has gofi's own playlists listed again.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the toast's timer and the commands that list the playlists again, or nil.
//   - bool: whether the message was the menu's.
func (m *Menu) Land(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ListedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Msg("could not list the playlists")

			return m.toasts.Push(ask.Error, toastAddFailedTitle, ask.LogBody), true
		}

		if !m.open && !m.covered() {
			m.show(&msg)
		}

		return nil, true
	case addedMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Str("playlist", msg.Name).Msg("could not add to the playlist")

			return m.toasts.Push(ask.Error, toastAddFailedTitle, ask.LogBody), true
		}

		added := m.toasts.Push(ask.Info, toastAddedPrefix+msg.Name, msg.Body)

		return tea.Batch(added, m.changed(changes.KindPlaylists)), true
	default:
		return nil, false
	}
}

// Holds reports whether a zone belongs to the menu.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the menu's box and its entries.
func (m *Menu) Holds(tag any) bool {
	switch tag.(type) {
	case menuItemZone, menuBoxZone:
		return true
	default:
		return false
	}
}

// Click chooses the entry of the menu a click hit, as enter does with the cursor on it.
//
// A click on an entry of a menu that has closed does nothing.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the add or the ask, or nil.
//   - bool: whether the zone is an entry of the menu.
func (m *Menu) Click(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(menuItemZone)
	if !ok {
		return nil, false
	}

	if !m.open {
		return nil, true
	}

	m.cursor = zone.index

	return m.Key(keymap.Enter), true
}

// request returns what the menu adds for a row: its track, or its album with all its tracks,
// loaded from the album's source.
//
// Parameters:
//   - row: the row under the cursor.
//
// Returns:
//   - AddRequest: the request.
//   - bool: whether the row is a track or an album.
func (m *Menu) request(row *view.Row) (AddRequest, bool) {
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
		return AddRequest{Load: nil, Title: "", Artist: "", Album: false}, false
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
//   - AddRequest: the request.
//   - bool: whether the TUI lists the album's source.
func (m *Menu) albumRequest(key, ref, title string) (AddRequest, bool) {
	src, ok := m.sources(key)
	if !ok || src.Browser == nil {
		return AddRequest{Load: nil, Title: "", Artist: "", Album: false}, false
	}

	browser := src.Browser

	return AddRequest{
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
//   - AddRequest: the request.
func itemRequest(item *queue.Item) AddRequest {
	added := *item

	added.From = catalog.Origin{Source: "", Ref: ""}

	return AddRequest{
		Load:  func(context.Context) ([]queue.Item, error) { return []queue.Item{added}, nil },
		Title: item.Title, Artist: item.Artist, Album: false,
	}
}

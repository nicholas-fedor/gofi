// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// addToMenu is the Add to playlist menu, which hangs under the row under the cursor and lists
// gofi's own playlists, then the row that creates one. It adds the row's track, or an album with
// all its tracks, to the playlist chosen.
type addToMenu struct {
	// request is what the menu adds.
	request addRequest
	// names are the names of gofi's own playlists, as they list.
	names []string
	// cursor is the position of the highlighted row, len(names) for the row that creates one.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// addRequest is what the Add to playlist menu adds: the items it loads, and what its toast says
// of them.
type addRequest struct {
	// load returns the items, such as an album's tracks once they load.
	load func(ctx context.Context) ([]playback.Item, error)
	// title is the track's title, or the album's.
	title string
	// artist is the track's artist, or "".
	artist string
	// album reports whether the request adds an album, whose toast counts its tracks.
	album bool
}

// playlistNamesMsg delivers the names of gofi's own playlists, which the Add to playlist menu
// opens on.
type playlistNamesMsg struct {
	// err is why the playlists could not be listed, or nil.
	err error
	// request is what the menu adds.
	request addRequest
	// names are the playlists' names.
	names []string
}

// playlistAddedMsg reports how adding to one of gofi's own playlists went.
type playlistAddedMsg struct {
	// err is why nothing was added, or nil.
	err error
	// name is the playlist's name.
	name string
	// body says what was added, such as Mezzanine · 11 tracks.
	body string
}

// Keys and copy of the Add to playlist menu, from the keymap and album detail boards and the
// playlist toasts legend.
const (
	// addToTitle is the menu's title.
	addToTitle = "Add to playlist"
	// newPlaylistCopy is the row that creates one of gofi's own playlists, in the menu and in the
	// Playlists view.
	newPlaylistCopy = "+ New playlist"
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

// openAddTo opens the Add to playlist menu for the row under the cursor once gofi's own
// playlists have listed: a track, or an album with all its tracks. A station goes in no playlist,
// which a toast says, and an artist opens no menu.
//
// Returns:
//   - tea.Cmd: the listing of the playlists, which delivers a playlistNamesMsg, the toast's
//     timer, or nil.
func (m *Model) openAddTo() tea.Cmd {
	lib := m.opts.Playlists

	row, ok := m.actionRow()
	if lib == nil || !ok {
		return nil
	}

	if row.kind == favorites.KindStation {
		return m.view.toasts.Push(toast.Info, toastNoStationTitle, toastNoStationBody)
	}

	request, ok := m.addRequest(&row)
	if !ok {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		all, err := lib.List(ctx)
		if err != nil {
			return playlistNamesMsg{err: fmt.Errorf("list playlists: %w", err), request: request, names: nil}
		}

		names := make([]string, 0, len(all))
		for i := range all {
			names = append(names, all[i].Name)
		}

		return playlistNamesMsg{err: nil, request: request, names: names}
	})
}

// landNames opens the Add to playlist menu on the playlists' names, with the cursor on the
// first, while no other menu shows.
//
// Parameters:
//   - msg: the names.
//
// Returns:
//   - tea.Cmd: the failure's toast, or nil.
func (m *Model) landNames(msg *playlistNamesMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not list the playlists")

		return m.view.toasts.Push(toast.Error, toastAddFailedTitle, toast.LogBody)
	}

	if m.view.menuOpen() || m.view.dialog != nil {
		return nil
	}

	m.view.addTo = addToMenu{request: msg.request, names: msg.names, cursor: 0, open: true}

	return nil
}

// addToPress handles a key press while the Add to playlist menu is open. The movement keys move
// the cursor, enter adds to the playlist under it, or opens the New playlist dialog, which adds
// to the playlist it creates, and esc or the menu's key closes it. The quit keys still quit, and
// every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the add, tea.Quit for a quit key, or nil.
func (m *Model) addToPress(key string) tea.Cmd {
	menu := &m.view.addTo

	switch key {
	case "q", keymap.Quit:
		return tea.Quit
	case keymap.Up, "k", keymap.Down, "j":
		menu.cursor = paging.Moved(menu.cursor, len(menu.names)+1, 0, key)
	case keymap.Enter:
		menu.open = false

		if menu.cursor >= len(menu.names) {
			request := menu.request
			m.openNewPlaylist(&request)

			return nil
		}

		return m.addTo(menu.names[menu.cursor], menu.request)
	case keymap.Esc, keymap.AddTo, keymap.AddToShift:
		menu.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// addTo adds what a request names to one of gofi's own playlists, outside the update loop.
//
// Parameters:
//   - name: the playlist's name.
//   - request: what to add.
//
// Returns:
//   - tea.Cmd: the add, which delivers a playlistAddedMsg, or nil while gofi keeps no playlists.
func (m *Model) addTo(name string, request addRequest) tea.Cmd {
	lib := m.opts.Playlists
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := request.load(ctx)
		if err != nil {
			return playlistAddedMsg{err: err, name: name, body: ""}
		}

		added, err := lib.Add(ctx, name, items)
		if err != nil {
			return playlistAddedMsg{err: fmt.Errorf("add to playlist: %w", err), name: name, body: ""}
		}

		return playlistAddedMsg{err: nil, name: added.Playlist.Name, body: request.body(len(items))}
	})
}

// landAdded takes in an add to one of gofi's own playlists: a toast names the playlist and what
// joined it, or says nothing could, and the Playlists view lists gofi's own playlists again.
//
// Parameters:
//   - msg: how the add went.
//
// Returns:
//   - tea.Cmd: the toast's timer and the commands that list the playlists again.
func (m *Model) landAdded(msg *playlistAddedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("playlist", msg.name).Msg("could not add to the playlist")

		return m.view.toasts.Push(toast.Error, toastAddFailedTitle, toast.LogBody)
	}

	return tea.Batch(m.view.toasts.Push(toast.Info, toastAddedPrefix+msg.name, msg.body), m.playlistsChanged())
}

// addRequest returns what the Add to playlist menu adds for a row: its track, or its album with
// all its tracks, loaded from the album's source.
//
// Parameters:
//   - row: the row under the cursor.
//
// Returns:
//   - addRequest: the request.
//   - bool: whether the row is a track or an album.
func (m *Model) addRequest(row *actionRow) (addRequest, bool) {
	switch {
	case row.item != nil:
		return itemRequest(*row.item), true
	case row.play != nil:
		return itemRequest(playItem(row.play)), true
	case row.favorite != nil && row.kind == favorites.KindTrack:
		return itemRequest(favoriteTrack(row.favorite).Item()), true
	case row.favorite != nil && row.kind == favorites.KindAlbum:
		return m.albumRequest(row.favorite.Source, row.favorite.Ref, row.favorite.Title)
	case row.kind == favorites.KindAlbum:
		return m.albumRequest(row.album.Source, row.album.Ref, row.album.Title)
	case row.kind == favorites.KindTrack:
		return itemRequest(row.track.Item()), true
	default:
		return addRequest{load: nil, title: "", artist: "", album: false}, false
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
//   - addRequest: the request.
//   - bool: whether the TUI lists the album's source.
func (m *Model) albumRequest(key, ref, title string) (addRequest, bool) {
	src, ok := m.lineup.byKey(key)
	if !ok || src.Browser == nil {
		return addRequest{load: nil, title: "", artist: "", album: false}, false
	}

	browser := src.Browser

	return addRequest{
		load:  func(ctx context.Context) ([]playback.Item, error) { return sources.AlbumItems(ctx, browser, ref) },
		title: title, artist: "", album: true,
	}, true
}

// itemRequest returns the request that adds one item, which keeps no list it was queued from.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - addRequest: the request.
func itemRequest(item playback.Item) addRequest {
	item.From = playback.Origin{Source: "", Ref: ""}

	return addRequest{
		load:  func(context.Context) ([]playback.Item, error) { return []playback.Item{item}, nil },
		title: item.Title, artist: item.Artist, album: false,
	}
}

// body says what a request added, for its toast: a track's title and artist, or an album's title
// and how many of its tracks joined.
//
// Parameters:
//   - count: how many items were added.
//
// Returns:
//   - string: the body, such as Teardrop · Massive Attack or Mezzanine · 11 tracks.
func (r *addRequest) body(count int) string {
	if r.album {
		return format.Join(r.title, format.Plural(count, "track"))
	}

	return format.Join(r.title, r.artist)
}

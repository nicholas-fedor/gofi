// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumAction is what to do with the tracks of an album once they have loaded, such as playAll.
type albumAction func(ctx context.Context, ctrl Controls, items []playback.Item) error

// browse handles the keys of the compact and full layouts: the view keys, the search and find
// keys, the keys that change the source, the favorite and add to playlist keys, which act on the
// row under the cursor, and the keys of the open view.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) browse(key string) tea.Cmd {
	for _, each := range tabs() {
		if key == each.key() {
			return m.openTab(each)
		}
	}

	if key == searchOpenKey {
		m.openSearch()

		return nil
	}

	if key == findKey && m.openFind() {
		return nil
	}

	if cmd, ok := m.sourceKey(key); ok {
		return cmd
	}

	switch key {
	case favoriteKey:
		return m.toggleFavorite()
	case addToKey, addToShiftKey:
		return m.openAddTo()
	default:
		return m.tabKey(key)
	}
}

// sourceKey handles the keys that change the source the open view lists: the active source on
// the Albums, Artists and Tracks views, and the Playlists view's own source there. [ and ] switch
// to the source before or after it, and the source menu key opens the source menu over the
// panel's source picker. The album detail, which has no source picker, takes [ and ] but leaves
// the source menu key, and so does the playlist detail.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil.
//   - bool: whether the key changes the source on the open view.
func (m *Model) sourceKey(key string) (tea.Cmd, bool) {
	switch m.view.tab {
	case tabAlbums, tabArtists, tabTracks:
		// These views list the active source.
	case tabPlaylists:
		return m.playlistSourceKey(key)
	case tabQueue, tabRadio, tabSources:
		return nil, false
	default:
		return nil, false
	}

	switch key {
	case "[":
		return m.switchSource(m.lineup.previous), true
	case "]":
		return m.switchSource(m.lineup.next), true
	case sourceMenuKey:
		if m.view.shelf.detail != nil {
			return nil, false
		}

		m.openMenu()

		return nil, true
	default:
		return nil, false
	}
}

// playlistSourceKey handles the keys that change the Playlists view's source: [ and ] switch to
// the source before or after it in its source menu's order, and the source menu key opens the
// menu, but not while a playlist's detail shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil.
//   - bool: whether the key changes the source.
func (m *Model) playlistSourceKey(key string) (tea.Cmd, bool) {
	switch key {
	case "[":
		return m.stepPlaylists(-1), true
	case "]":
		return m.stepPlaylists(1), true
	case sourceMenuKey:
		if m.view.lists.shelf.detail != nil {
			return nil, false
		}

		m.openMenu()

		return nil, true
	default:
		return nil, false
	}
}

// albumKey handles the keys of the Albums tab, in the list and the grid. Enter opens the album
// detail of the album under the cursor, a and A add the album to the queue, the sort menu key
// opens the sort menu over the panel's sort picker, and esc leaves an artist's albums.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) albumKey(key string) tea.Cmd {
	switch key {
	case enterKey:
		return m.openDetail()
	case addKey, addAlbumKey, addAlbumShiftKey:
		return m.addAlbum()
	case sortMenuKey:
		m.openSort()

		return nil
	case escKey:
		if !m.view.artist.set() {
			return nil
		}

		return m.leaveArtist()
	default:
		length, _ := m.view.shelf.albums.length()

		// A key that moves the cursor puts it where the user wants it.
		m.view.shelf.held = ""
		m.view.shelf.albumList.cursor = moved(m.view.shelf.albumList.cursor, length, listRows(m.height), key)
		m.follow()

		return m.loadAlbums()
	}
}

// addAlbum appends the album under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil when there is no album to add.
func (m *Model) addAlbum() tea.Cmd {
	return m.withAlbum(addAll)
}

// withAlbum loads the tracks of the album under the cursor and hands them to fn, outside the
// update loop.
//
// Parameters:
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (m *Model) withAlbum(fn albumAction) tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	album, ok := m.view.shelf.albums.row(m.view.shelf.albumList.cursor)
	if !ok {
		return nil
	}

	return m.loadAlbum(&src, album.Ref, fn)
}

// loadAlbum loads the tracks of an album from its source and hands them to fn, outside the
// update loop. The work runs under the root context rather than the source's generation, so
// switching source does not cancel it. The outcome comes back as a tracksMsg, which carries the
// source and the generation the key was pressed in, so the load sets the source's status.
//
// Parameters:
//   - src: the album's source.
//   - ref: the Ref of the album.
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) loadAlbum(src *Source, ref string, fn albumAction) tea.Cmd {
	_, gen := m.lineup.generation()
	browser, key, ctrl := src.Browser, src.Key, m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := albumItems(ctx, browser, ref)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
		}

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen, playlist: false}
	})
}

// switchSource makes another source active and lists it from its first album, and from its
// first artist or track while the Artists or Tracks view shows. The switch starts a new
// generation, which cancels the requests made for the source before it, and drops the artist
// filter and closes the album detail, whose Refs only mean something to the source before it.
//
// Parameters:
//   - step: the move to the other source, such as [sourceSet.next].
//
// Returns:
//   - tea.Cmd: the commands for the new source's first pages, or nil when there is no other
//     source.
func (m *Model) switchSource(step func() bool) tea.Cmd {
	if !step() {
		return nil
	}

	m.view.artist = artistFilter{ref: "", name: ""}
	m.view.shelf.detail = nil
	m.showSource()

	return tea.Batch(m.loadAlbums(), m.reopenTab())
}

// refreshSource drops what the active source's browser keeps and lists the source again from
// its first album, with the artist filter kept, or refreshes the Playlists view's source while
// that view shows. The refresh starts a new generation, which
// cancels the requests made before it, so their pages never land. It is how a listing that
// failed to load is asked for again. An open album detail loads its tracks again too, and the
// Artists or Tracks view, while it shows, lists the source again from the top.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the album's tracks, or nil when there is no
//     source.
func (m *Model) refreshSource() tea.Cmd {
	if m.view.tab == tabPlaylists && !tabHidden(&m.view) {
		return m.refreshPlaylists()
	}

	m.lineup.refresh()
	m.showSource()

	return tea.Batch(m.loadAlbums(), m.reloadDetail(), m.reopenTab())
}

// showSource lists the active source: it names it, offers its album orders in the sort menu,
// and empties the albums, the cursor and the scroll position.
func (m *Model) showSource() {
	src, _ := m.lineup.active()

	m.view.shelf.source = src.Name
	m.view.sort.offer(src.Sorts)
	m.view.shelf.albums.reset()

	m.view.shelf.albumList = list{cursor: 0, offset: 0}
	m.view.shelf.held = ""
}

// follow keeps the album cursor within the albums known so far and scrolls the list to show it.
func (m *Model) follow() {
	m.view.shelf.follow(listRows(m.height))
}

// playAll replaces the queue with items and plays the first.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to play.
//
// Returns:
//   - error: the controller's refusal.
func playAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Play(ctx, items, 0)
	if err != nil {
		return fmt.Errorf("play: %w", err)
	}

	return nil
}

// addAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func addAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}

// moved returns where a list cursor goes for a movement key.
//
// Parameters:
//   - cursor: the current cursor.
//   - count: how many rows the list has.
//   - page: how many rows page up and page down move.
//   - key: the key press. Other keys keep the cursor where it is, within the list.
//
// Returns:
//   - int: the new cursor, from 0 to count-1, or 0 for an empty list.
func moved(cursor, count, page int, key string) int {
	switch key {
	case "j", "down":
		cursor++
	case "k", "up":
		cursor--
	case "g", "home":
		cursor = 0
	case "G", "end":
		cursor = count
	case "pgdown":
		cursor += page
	case "pgup":
		cursor -= page
	default:
		// Other keys only clamp the cursor.
	}

	return max(min(cursor, count-1), 0)
}

// listMoves reports whether a key moves the cursor. It asks moved where the key takes the
// middle row of a three-row list: every key moved handles leaves that row, and every other key
// stays on it, so the two agree on the list keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key is a list key.
func listMoves(key string) bool {
	const middle, rows, page = 1, 3, 1

	return moved(middle, rows, page, key) != middle
}

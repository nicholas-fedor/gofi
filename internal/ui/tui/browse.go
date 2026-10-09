// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// browse handles the keys of the compact layout: the tab keys and the keys of the open list. On
// the Albums tab, sourceMenuKey opens the source menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) browse(key string) tea.Cmd {
	for _, each := range tabs() {
		if key == each.key() {
			m.view.tab = each

			return nil
		}
	}

	if m.view.tab != tabAlbums {
		return nil
	}

	switch key {
	case "enter":
		return m.playAlbum()
	case "a":
		return m.addAlbum()
	case "[":
		return m.switchSource(m.lineup.previous)
	case "]":
		return m.switchSource(m.lineup.next)
	case sourceMenuKey:
		m.openMenu()

		return nil
	default:
		length, _ := m.view.albums.length()

		m.view.albumList.cursor = moved(m.view.albumList.cursor, length, compactListRows(m.height), key)
		m.follow()

		return m.loadAlbums()
	}
}

// playAlbum replaces the queue with the album under the cursor and plays it.
//
// Returns:
//   - tea.Cmd: the play command, or nil when there is no album to play.
func (m *Model) playAlbum() tea.Cmd {
	return m.withAlbum(func(ctx context.Context, ctrl Controls, items []playback.Item) error {
		return ctrl.Play(ctx, items, 0)
	})
}

// addAlbum appends the album under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil when there is no album to add.
func (m *Model) addAlbum() tea.Cmd {
	return m.withAlbum(func(ctx context.Context, ctrl Controls, items []playback.Item) error {
		return ctrl.Add(ctx, items)
	})
}

// withAlbum loads the tracks of the album under the cursor and hands them to fn, outside the
// update loop. The work runs under the root context rather than the source's generation, so
// switching source does not cancel it. The outcome comes back as a tracksMsg, which carries the
// source and the generation the key was pressed in, so the load sets the source's status.
//
// Parameters:
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (m *Model) withAlbum(fn func(ctx context.Context, ctrl Controls, items []playback.Item) error) tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	album, ok := m.view.albums.row(m.view.albumList.cursor)
	if !ok {
		return nil
	}

	_, gen := m.lineup.generation()
	browser, key, ctrl := src.Browser, src.Key, m.ctrl

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := albumItems(ctx, browser, album.Ref)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen}
		}

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen}
	})
}

// switchSource makes another source active and lists it from its first album. The switch
// starts a new generation, which cancels the requests made for the source before it.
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

	m.showSource()

	return m.loadAlbums()
}

// refreshSource drops what the active source's browser keeps and lists the source again from
// its first album. The refresh starts a new generation, which cancels the requests made before
// it, so their pages never land. It is how a listing that failed to load is asked for again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil when there is no source.
func (m *Model) refreshSource() tea.Cmd {
	m.lineup.refresh()
	m.showSource()

	return m.loadAlbums()
}

// showSource lists the active source: it names it and empties the albums, the cursor and the
// scroll position.
func (m *Model) showSource() {
	src, _ := m.lineup.active()

	m.view.source = src.Name
	m.view.albums.reset()

	m.view.albumList = list{cursor: 0, offset: 0}
}

// follow keeps the album cursor within the albums known so far and scrolls the list to show it.
func (m *Model) follow() {
	length, _ := m.view.albums.length()
	pos := &m.view.albumList

	pos.cursor = max(min(pos.cursor, length-1), 0)
	pos.offset = scrolled(pos.offset, pos.cursor, compactListRows(m.height))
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

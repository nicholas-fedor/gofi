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

// browse handles the keys of the compact layout: the tab keys, the search key and the keys of
// the open list.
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

	if key == searchOpenKey {
		m.openSearch()

		return nil
	}

	if m.view.tab != tabAlbums {
		return nil
	}

	return m.albumKey(key)
}

// albumKey handles the keys of the Albums tab. The source menu key opens the source menu, and
// esc leaves an artist's albums.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) albumKey(key string) tea.Cmd {
	switch key {
	case enterKey:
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
	case "esc":
		if !m.view.artist.set() {
			return nil
		}

		return m.leaveArtist()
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
	return m.withAlbum(playAll)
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

	album, ok := m.view.albums.row(m.view.albumList.cursor)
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
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen}
		}

		return tracksMsg{loadErr: nil, playErr: fn(ctx, ctrl, items), key: key, gen: gen}
	})
}

// switchSource makes another source active and lists it from its first album. The switch
// starts a new generation, which cancels the requests made for the source before it, and drops
// the artist filter, whose Ref only means something to the source before it.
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
	m.showSource()

	return m.loadAlbums()
}

// refreshSource drops what the active source's browser keeps and lists the source again from
// its first album, with the artist filter kept. The refresh starts a new generation, which
// cancels the requests made before it, so their pages never land. It is how a listing that
// failed to load is asked for again.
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

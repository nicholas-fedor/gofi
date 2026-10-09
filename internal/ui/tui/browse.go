// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// browse handles the keys of the compact layout: the tab keys and the keys of the open list.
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
	default:
		m.view.albumList.cursor = moved(m.view.albumList.cursor, len(m.view.albums), compactListRows(m.height), key)

		return nil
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
// update loop.
//
// Parameters:
//   - fn: what to do with the album's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no library or no album.
func (m *Model) withAlbum(fn func(ctx context.Context, ctrl Controls, items []playback.Item) error) tea.Cmd {
	cursor := m.view.albumList.cursor
	if m.opts.Library == nil || cursor >= len(m.view.albums) {
		return nil
	}

	lib, ctrl, album := m.opts.Library, m.ctrl, m.view.albums[cursor]

	return m.call(func(ctx context.Context) error {
		items, err := albumItems(ctx, lib, &album)
		if err != nil {
			return err
		}

		return fn(ctx, ctrl, items)
	})
}

// setAlbums stores loaded albums and their total and keeps the cursor in range, or logs why
// loading failed.
//
// Parameters:
//   - msg: the load result.
func (m *Model) setAlbums(msg *albumsMsg) {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not load the library")

		return
	}

	m.view.albums = msg.albums
	m.view.albumTotal = len(msg.albums)
	m.view.albumList.cursor = moved(m.view.albumList.cursor, len(m.view.albums), 0, "")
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

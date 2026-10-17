// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// openPlaylists readies the Playlists view as it opens. The first time it opens, and when the
// source it listed is gone, it lists the first source of its source menu, gofi's own playlists
// when gofi keeps them. Otherwise it keeps its listing and asks for the pages still missing.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (m *Model) openPlaylists() tea.Cmd {
	lists := m.view.lists

	if _, ok := m.lineup.playlistSource(lists.key); !ok {
		listed := m.lineup.playlistSources()
		if len(listed) == 0 {
			return nil
		}

		lists.show(&listed[0])
	}

	return m.loadPlaylists()
}

// choosePlaylists makes the Playlists view list the source with key from its first playlist.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when the source is the one the
//     view lists already or no source the view lists has key.
func (m *Model) choosePlaylists(key string) tea.Cmd {
	src, ok := m.lineup.playlistSource(key)
	if !ok || key == m.view.lists.key {
		return nil
	}

	m.view.lists.show(&src)

	return m.loadPlaylists()
}

// stepPlaylists makes the Playlists view list the source before or after the one it lists, in the
// order of its source menu, wrapping around at either end.
//
// Parameters:
//   - by: 1 for the source after, or -1 for the one before.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when the view lists one source
//     or none.
func (m *Model) stepPlaylists(by int) tea.Cmd {
	listed := m.lineup.playlistSources()
	count := len(listed)

	if count <= 1 {
		return nil
	}

	at := max(slices.IndexFunc(listed, func(src Source) bool { return src.Key == m.view.lists.key }), 0)

	return m.choosePlaylists(listed[(at+by+count)%count].Key)
}

// refreshPlaylists drops what the Playlists view's source keeps and lists it again from its first
// playlist, as ctrl+r does for the active source. An open playlist detail loads its tracks again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the playlist's tracks, or nil when the view
//     lists no source.
func (m *Model) refreshPlaylists() tea.Cmd {
	lists := m.view.lists

	src, ok := m.lineup.playlistSource(lists.key)
	if !ok {
		return nil
	}

	m.lineup.refreshKey(src.Key)

	detail := lists.shelf.detail

	lists.show(&src)

	lists.shelf.detail = detail

	return tea.Batch(m.loadPlaylists(), m.reloadPlaylist())
}

// loadPlaylists asks the Playlists view's source for the pages of playlists missing around the
// cursor, or around the cards while the grid shows, under the view's generation.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing.
func (m *Model) loadPlaylists() tea.Cmd {
	lists := m.view.lists

	if _, ok := m.lineup.playlistSource(lists.key); !ok {
		return nil
	}

	visible := listRows(m.height)
	if lists.shelf.grid.on {
		visible = lists.shelf.grid.visible()
	}

	return m.fetchPlaylists(lists.shelf.albums.Missing(lists.shelf.albumList.Cursor, visible))
}

// fetchPlaylists asks the Playlists view's source for pages of its playlists under the view's
// generation, which land as pages of albums.
//
// Parameters:
//   - pages: the indexes of the pages, which [paging.Window.Missing] has marked in flight.
//
// Returns:
//   - tea.Cmd: one command per page, or nil when the view lists no source or there is no page.
func (m *Model) fetchPlaylists(pages []int) tea.Cmd {
	lists := m.view.lists

	src, ok := m.lineup.playlistSource(lists.key)
	if !ok || src.Lists == nil {
		return nil
	}

	ctx, gen := lists.generation()
	size := lists.shelf.albums.Size()

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		query := sources.ListQuery{Offset: index * size, Limit: size}

		cmds = append(cmds, askPlaylists(ctx, gen, src.Lists, src.Key, index, query))
	}

	return tea.Batch(cmds...)
}

// landPage takes in a page of albums or playlists: the Playlists view's playlists or the Albums
// tab's albums.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (m *Model) landPage(msg *albumPageMsg) tea.Cmd {
	if msg.playlists {
		return m.landPlaylists(msg)
	}

	return m.landAlbums(msg)
}

// landPlaylists takes in a page of the Playlists view's playlists and asks for the pages still
// missing. A page asked for in an older generation of the view, or of another source, is stale and
// dropped. The outcome sets the source's status, and once the total of the listing is known, the
// source's count of playlists, which its source menu shows, and which the sidebar shows for a
// source that keeps playlists alone. An open playlist detail takes its playlist's row as the page
// gives it.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (m *Model) landPlaylists(msg *albumPageMsg) tea.Cmd {
	lists := m.view.lists

	if _, gen := lists.generation(); msg.gen != gen || msg.key != lists.key {
		return nil
	}

	m.lineup.noted(msg.key, msg.err)

	if msg.err != nil {
		m.log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load playlists")
		lists.shelf.albums.Fail(msg.index, msg.err)

		return nil
	}

	lists.shelf.albums.Store(msg.index, msg.page)
	keepPlaylistRow(lists)

	if total, more := lists.shelf.albums.Length(); !more {
		m.lineup.tallied(msg.key, kindPlaylists, total)
	}

	lists.shelf.follow(listRows(m.height))

	return m.loadPlaylists()
}

// playlistKey handles the keys of the Playlists view's list and grid. Enter opens the detail of
// the playlist under the cursor, or the New playlist dialog on the row that creates one, a and A
// add its tracks to the queue, and the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) playlistKey(key string) tea.Cmd {
	lists := m.view.lists

	switch key {
	case keymap.Enter:
		if lists.shelf.creating() {
			m.openNewPlaylist(nil)

			return nil
		}

		return m.openPlaylist()
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return m.withPlaylist(addAll)
	default:
		length := lists.shelf.rows()

		lists.shelf.albumList.Cursor = paging.Moved(lists.shelf.albumList.Cursor, length, listRows(m.height), key)
		lists.shelf.follow(listRows(m.height))

		return m.loadPlaylists()
	}
}

// withPlaylist loads the tracks of the playlist under the Playlists view's cursor and hands them
// to fn, outside the update loop.
//
// Parameters:
//   - fn: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the view lists no source or the cursor is on no loaded
//     playlist.
func (m *Model) withPlaylist(fn albumAction) tea.Cmd {
	lists := m.view.lists

	src, ok := m.lineup.playlistSource(lists.key)
	if !ok {
		return nil
	}

	playlist, ok := lists.shelf.albums.Row(lists.shelf.albumList.Cursor)
	if !ok {
		return nil
	}

	return m.loadPlaylist(&src, playlist.Ref, fn)
}

// resizePlaylists fits the Playlists view to the window: its list keeps its cursor in sight, its
// detail fits the panel, and the pages the taller panel shows load, once the view lists a source.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (m *Model) resizePlaylists() tea.Cmd {
	lists := m.view.lists

	lists.shelf.follow(listRows(m.height))

	if lists.shelf.detail != nil {
		lists.shelf.detail.resize(panelHeight(m.height))
	}

	return m.loadPlaylists()
}

// loadShelf asks for the rows missing around the cursor of the open view's shelf: the Playlists
// view's playlists while it is open, and the Albums tab's albums otherwise.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil.
func (m *Model) loadShelf() tea.Cmd {
	if m.view.tab == tabPlaylists {
		return m.loadPlaylists()
	}

	return m.loadAlbums()
}

// openShelfDetail opens the detail of the row under the cursor of the open view's shelf: a
// playlist's on the Playlists view, and an album's otherwise.
//
// Returns:
//   - tea.Cmd: the command that loads its tracks, or nil.
func (m *Model) openShelfDetail() tea.Cmd {
	if m.view.tab == tabPlaylists {
		return m.openPlaylist()
	}

	return m.openDetail()
}

// follow keeps a shelf's cursor within the rows known so far, the row that creates a playlist
// among them, and scrolls its list to show it.
//
// Parameters:
//   - rows: how many rows of the list show.
func (s *shelf) follow(rows int) {
	length := s.rows()
	pos := &s.albumList

	pos.Cursor = max(min(pos.Cursor, length-1), 0)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, rows, s.bound())
}

// rows returns how many rows the shelf's list holds as far as it knows: its albums or playlists,
// and the row that creates a playlist once the list of gofi's own has loaded.
//
// Returns:
//   - int: the rows.
func (s *shelf) rows() int {
	length, more := s.albums.Length()
	if s.creates && !more {
		return length + 1
	}

	return length
}

// bound returns how many rows the shelf's list scrolls through, as [paging.Window.Bound] gives it, with
// the row that creates a playlist.
//
// Returns:
//   - int: the rows, or [math.MaxInt] for no bound.
func (s *shelf) bound() int {
	if _, more := s.albums.Length(); s.creates && !more {
		return s.rows()
	}

	return s.albums.Bound()
}

// creating reports whether the cursor is on the row that creates a playlist.
//
// Returns:
//   - bool: whether it is.
func (s *shelf) creating() bool {
	length, more := s.albums.Length()

	return s.creates && !more && s.albumList.Cursor == length
}

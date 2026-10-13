// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
)

// localCountMsg delivers how many albums the local files hold, after a scan changed the index.
type localCountMsg struct {
	// err is why the albums could not be counted, or nil.
	err error
	// total is how many albums the local files hold.
	total int
}

// countLocal counts the albums of the local files, so the sidebar and the Local card show the
// count a scan left, whether or not the local files are the active source.
//
// Returns:
//   - tea.Cmd: the count, which delivers a localCountMsg, or nil when there are no local files.
func (m *Model) countLocal() tea.Cmd {
	src, ok := m.lineup.byKey(local.Name)
	if !ok || src.Browser == nil {
		return nil
	}

	browser := src.Browser

	return m.run(func(ctx context.Context) tea.Msg {
		page, err := browser.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sources.SortAdded})
		if err != nil {
			return localCountMsg{err: fmt.Errorf("count local albums: %w", err), total: 0}
		}

		return localCountMsg{err: nil, total: page.Total}
	})
}

// keepAlbum moves the cursor back to the album it was on before the local files were listed
// again, once the album's row has loaded. Albums added or removed before it move it by a few
// rows, so it is looked for among the rows around the cursor.
func (m *Model) keepAlbum() {
	ref := m.view.shelf.held
	if ref == "" {
		return
	}

	index, ok := m.view.shelf.albums.find(func(album *sources.Album) bool { return album.Ref == ref })
	if !ok {
		return
	}

	m.view.shelf.albumList.cursor = index
	m.view.shelf.held = ""
}

// landLibrary takes in what changes in the music folders while the TUI runs: how far a whole
// scan has come, how the folders are kept current, and the local files' count after a scan.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was one of them.
func (m *Model) landLibrary(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case scanProgressMsg:
		m.view.sources.local.scanning, m.view.sources.local.percent = msg.running, msg.percent
	case libraryWatchMsg:
		m.view.sources.local.watching = msg.status.Watching
		m.view.sources.local.poll = int(msg.status.PollEvery / time.Minute)
		m.view.sources.local.missing = msg.status.Missing
		m.view.sources.local.folders = slices.Clone(msg.status.Folders)
	case localCountMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not count the local albums")

			return true
		}

		m.lineup.counted(local.Name, msg.total)
	default:
		return false
	}

	return true
}

// relistLocal lists the local files again after a scan changed the index, while they are the
// active source. Unlike a refresh, the cursor and the scroll position stay, and the cursor goes
// back to its album once the album's row loads. An open album detail loads its tracks again,
// and the Artists or Tracks view, while it shows, lists the files again from the top.
//
// Returns:
//   - tea.Cmd: the commands for the pages around the cursor and the album's tracks, or nil
//     while the local files are not the active source.
func (m *Model) relistLocal() tea.Cmd {
	src, ok := m.lineup.active()
	if !ok || src.Key != local.Name {
		return nil
	}

	held := ""
	if album, loaded := m.view.shelf.albums.row(m.view.shelf.albumList.cursor); loaded {
		held = album.Ref
	}

	m.lineup.refresh()
	m.view.shelf.albums.reset()

	m.view.shelf.held = held

	return tea.Batch(m.loadAlbums(), m.reloadDetail(), m.reopenTab())
}

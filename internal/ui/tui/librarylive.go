// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// scanProgressMsg tells the model how far a whole scan of the music folders has come, which the
// Local card shows in place of its status while the scan runs.
type scanProgressMsg struct {
	// percent is how far the scan has come, from 0 to 100.
	percent int
	// running reports whether the scan runs. The last message of a scan says it ended.
	running bool
}

// libraryWatchMsg tells the model how the running gofi keeps the music folders current, which
// the Local card's details show.
type libraryWatchMsg struct {
	// status is how the folders are kept current.
	status watch.Status
}

// localCountMsg delivers how many albums, artists and tracks the local files hold, at startup and
// after a scan changed the index.
type localCountMsg struct {
	// err is why the local files could not be counted, or nil.
	err error
	// counts holds how many of each kind the local files hold, for each kind their index lists.
	counts map[countKind]int
}

// countLocal counts the albums, artists and tracks of the local files from their index, so the
// sidebar and the Local card show the counts a scan left, whether or not the local files are the
// active source, in every view.
//
// Returns:
//   - tea.Cmd: the count, which delivers a localCountMsg, or nil when there are no local files.
func (m *Model) countLocal() tea.Cmd {
	src, ok := m.lineup.byKey(sources.LocalKey)
	if !ok || src.Browser == nil {
		return nil
	}

	browser := src.Browser

	return m.run(func(ctx context.Context) tea.Msg {
		totals, err := sources.CountListings(ctx, browser)
		if err != nil {
			return localCountMsg{err: fmt.Errorf("count local files: %w", err), counts: nil}
		}

		return localCountMsg{err: nil, counts: countsOf(totals)}
	})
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
		m.view.sources.Scan(msg.running, msg.percent)
	case libraryWatchMsg:
		m.view.sources.Watch(&msg.status)
	case localCountMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not count the local files")

			return true
		}

		for kind, total := range msg.counts {
			m.lineup.tallied(sources.LocalKey, kind, total)
		}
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
	if !ok || src.Key != sources.LocalKey {
		return nil
	}

	m.view.albums.Relist()
	m.lineup.refresh()

	return tea.Batch(m.view.albums.Load(), m.reloadDetail(), m.reopenTab())
}

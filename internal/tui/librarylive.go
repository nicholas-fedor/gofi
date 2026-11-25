// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// localCountMsg delivers how many albums, artists and tracks the local files hold, at startup and
// after a scan changed the index.
type localCountMsg struct {
	// err is why the local files could not be counted, or nil.
	err error
	// counts holds how many of each kind the local files hold, for each kind their index lists.
	counts map[sourcelist.CountKind]int
}

// countLocal counts the albums, artists and tracks of the local files from their index. That way
// the sidebar and the Local card show the counts a scan left in every view, whether or not the
// local files are the active source.
//
// Returns:
//   - tea.Cmd: the count, which delivers a localCountMsg, or nil when there are no local files.
func (m *Model) countLocal() tea.Cmd {
	src, ok := m.follower.ByKey(source.LocalKey)
	if !ok || src.Browser == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		totals, err := source.CountListings(ctx, &src)
		if err != nil {
			return localCountMsg{err: fmt.Errorf("count local files: %w", err), counts: nil}
		}

		return localCountMsg{err: nil, counts: sourcelist.CountsOf(totals)}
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
	case ask.ScanProgressMsg:
		m.view.panel.SourcesView().Scan(msg.Running, msg.Percent)
	case ask.WatchMsg:
		m.view.panel.SourcesView().Watch(&msg.Status)
	case localCountMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not count the local files")

			return true
		}

		for kind, total := range msg.counts {
			m.follower.Tallied(source.LocalKey, kind, total)
		}
	default:
		return false
	}

	return true
}

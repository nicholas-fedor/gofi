// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// FoldersView is the Sources view as it shows what changes in the music folders.
type FoldersView interface {
	// Scan shows how far a whole scan of the music folders has come.
	Scan(running bool, percent int)
	// Watch shows how the music folders are kept current.
	Watch(status *source.WatchStatus)
}

// localCountMsg delivers how many albums, artists, and tracks the local files hold, at startup and
// after a scan changed the index.
type localCountMsg struct {
	// err is why the local files could not be counted, or nil.
	err error
	// counts maps each kind the local files' index lists to how many of it the local files have.
	counts map[sourcelist.CountKind]int
}

// CountLocal counts the albums, artists, and tracks of the local files from their index.
//
// That way the sidebar and the Local card show the counts a scan left in every view, even when
// the local files are not the active source.
//
// Parameters:
//   - run: turns the count into a command that runs outside the update loop.
//
// Returns:
//   - tea.Cmd: the count, whose message [Sources.LandLibrary] takes, or nil when there are no local
//     files.
func (s *Sources) CountLocal(run ask.Run) tea.Cmd {
	src, ok := s.follower.ByKey(source.LocalKey)
	if !ok || src.Browser == nil {
		return nil
	}

	return run(func(ctx context.Context) tea.Msg {
		totals, err := source.CountListings(ctx, &src)
		if err != nil {
			return localCountMsg{err: fmt.Errorf("count local files: %w", err), counts: nil}
		}

		return localCountMsg{err: nil, counts: sourcelist.CountsOf(totals)}
	})
}

// LandLibrary takes in what changes in the music folders while the TUI runs. That is how far a
// whole scan has come, how the folders are kept current, and the local files' count after a scan.
//
// Parameters:
//   - msg: the message.
//   - folders: the Sources view, which shows the scan and the watch.
//   - log: receives the failure of a count.
//
// Returns:
//   - bool: whether the message was one of them.
func (s *Sources) LandLibrary(msg tea.Msg, folders FoldersView, log *zerolog.Logger) bool {
	switch msg := msg.(type) {
	case ask.ScanProgressMsg:
		folders.Scan(msg.Running, msg.Percent)
	case ask.WatchMsg:
		folders.Watch(&msg.Status)
	case localCountMsg:
		if msg.err != nil {
			log.Warn().Err(msg.err).Msg("could not count the local files")

			return true
		}

		for kind, total := range msg.counts {
			s.follower.Tallied(source.LocalKey, kind, total)
		}
	default:
		return false
	}

	return true
}

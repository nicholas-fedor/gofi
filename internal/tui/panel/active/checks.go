// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// checkedMsg delivers the outcome of checking a server whose status no call had told yet.
type checkedMsg struct {
	// err is the check's failure, or nil.
	err error
	// key is the key of the server.
	key string
}

// Check checks each server whose status no call has told yet, as Test in the Sources view does,
// once for each time the registry built it. The cards and the sidebar then show each server's
// status soon after gofi starts, and after a server is added or edited.
//
// Parameters:
//   - run: turns each check into a command that runs outside the update loop.
//
// Returns:
//   - tea.Cmd: the checks, whose messages [Sources.LandCheck] takes, or nil when none is due.
func (s *Sources) Check(run ask.Run) tea.Cmd {
	var checks []tea.Cmd

	due := s.follower.TakeUnchecked()

	for i := range due {
		key, test, built := due[i].Key, due[i].Test, due[i].Err

		switch {
		case test != nil:
			checks = append(checks, run(func(ctx context.Context) tea.Msg {
				_, err := test(ctx)

				return checkedMsg{err: err, key: key}
			}))
		case built != nil:
			checks = append(checks, func() tea.Msg { return checkedMsg{err: built, key: key} })
		default:
		}
	}

	return tea.Batch(checks...)
}

// LandCheck takes in the outcome of a check and sets the server's status from it, whatever the
// active source. A failure is logged.
//
// Parameters:
//   - msg: the message.
//   - log: receives the failure of a check.
//
// Returns:
//   - bool: whether the message was a check's outcome.
func (s *Sources) LandCheck(msg tea.Msg, log *zerolog.Logger) bool {
	checked, ok := msg.(checkedMsg)
	if !ok {
		return false
	}

	if checked.err != nil {
		log.Warn().Err(checked.err).Str("source", checked.key).Msg("source check failed")
	}

	s.follower.Report(checked.key, checked.err)

	return true
}

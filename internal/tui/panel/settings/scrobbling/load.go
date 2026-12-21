// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobbling

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// unlinkedMsg delivers the outcome of unlinking a scrobbling service.
type unlinkedMsg struct {
	// err is the failure, or nil.
	err error
}

// LinksMsg delivers how the scrobbling services are linked. The caller logs Err whether the view
// still shows or not.
type LinksMsg struct {
	// Err is why the links could not be read, or nil.
	Err error
	// statuses are ListenBrainz, Last.fm, and the music servers.
	statuses []scrobble.Status
}

// Update takes in the outcome of one of the section's calls.
//
// The calls read how the scrobbling services are linked, or unlink one, after which the section
// reads the links again.
//
// A change of the links made elsewhere, such as a link the dialog made, reads them again too, and a
// failed read keeps the links shown.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read of the links, with the ask for the log of a failed unlink, or nil.
//   - bool: whether the message was the section's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case LinksMsg:
		if msg.Err == nil {
			s.links = msg.statuses
		}

		return nil, true
	case unlinkedMsg:
		if msg.err != nil {
			failed := ask.LogMsg{Err: msg.err, Msg: "could not unlink the scrobbling service"}

			return tea.Batch(ask.Ask(failed), s.LoadLinks()), true
		}

		return s.LoadLinks(), true
	case ask.ScrobbleChangedMsg, ask.LinkedMsg:
		return s.LoadLinks(), true
	default:
		return nil, false
	}
}

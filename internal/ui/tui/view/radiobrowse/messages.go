// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// AddedMsg delivers the outcome of adding a station Browse found to the stations, which the
// caller lists again and reports.
type AddedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Name is the station's name.
	Name string
}

// pageMsg delivers one page of the stations of a query, or why it could not be loaded.
type pageMsg struct {
	// err is the failure, or nil.
	err error
	// found are the page's stations.
	found []directory.Station
	// gen is the query's number.
	gen uint64
	// index is the page's place in the listing.
	index int
}

// tickMsg starts the query of the search text once typing has paused.
type tickMsg struct {
	// typed is the number of the edit the pause follows.
	typed uint64
}

// listMsg delivers the tag, country or language list a picker offers, or why it could not be
// loaded.
type listMsg struct {
	// err is the failure, or nil.
	err error
	// counts are the entries, as the directory lists them.
	counts []directory.Count
	// kind is the picker.
	kind Picker
}

// Update takes in the messages of Browse, which arrive whether it shows or not: the pages of its
// queries, the pauses in typing and the lists its pickers offer.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was Browse's.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.land(&msg), true
	case tickMsg:
		if msg.typed != s.typed || s.query.Text() == s.asked {
			return nil, true
		}

		return s.restart(), true
	case listMsg:
		s.landList(&msg)

		return nil, true
	default:
		return nil, false
	}
}

// land takes in one page of stations. A page of an older query is dropped.
//
// Parameters:
//   - msg: the page or its failure.
//
// Returns:
//   - tea.Cmd: the commands for the pages the cursor still needs, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	if msg.gen != s.gen {
		return nil
	}

	if msg.err != nil {
		s.results.Fail(msg.index, msg.err)

		return nil
	}

	s.results.Store(msg.index, media.Page[directory.Station]{Items: msg.found, Total: media.TotalUnknown})

	return s.fetch()
}

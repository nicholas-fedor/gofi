// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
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
	list.PageMsg[directory.Station]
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

// Toast copy of Browse's adds. No board shows it.
const (
	// addedTitle reports a station Browse added to the stations.
	addedTitle = "Added to stations"
	// addFailedTitle reports a station Browse could not add.
	addFailedTitle = "Could not add station"
)

// Update takes in the messages of Browse, which arrive whether it shows or not: the pages of its
// queries, the pauses in typing and the lists its pickers offer.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was Browse's.
func (s *Browser) Update(msg tea.Msg) (tea.Cmd, bool) {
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
	case AddedMsg:
		return landAdded(&msg), true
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
func (s *Browser) land(msg *pageMsg) tea.Cmd {
	if !s.results.Land(&msg.PageMsg, s.gen) || msg.Err != nil {
		return nil
	}

	return s.fetch()
}

// landAdded takes in the outcome of adding a station Browse found, whether Browse still shows or
// not: the views that list the stations list them again, and a toast names it. A station the
// stations hold already says so. Another failure asks for the failure's toast.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the asks for the stations to list again and for the toast.
func landAdded(msg *AddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.Err, stations.ErrExists):
		return panel.Ask(panel.ToastMsg{Err: nil, Title: caption.StationKept, Body: msg.Name, Kind: toast.Info})
	case msg.Err != nil:
		title, body, ok := toast.Failure(msg.Err, addFailedTitle)
		if !ok {
			return nil
		}

		return panel.Ask(panel.ToastMsg{Err: msg.Err, Title: title, Body: body, Kind: toast.Error})
	default:
		added := panel.ToastMsg{Err: nil, Title: addedTitle, Body: msg.Name, Kind: toast.Info}

		return tea.Batch(panel.Ask(panel.ChangedMsg{Kind: changes.KindStations}), panel.Ask(added))
	}
}

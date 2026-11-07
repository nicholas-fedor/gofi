// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// AddMsg asks the caller for the add flow of a kind of source, which the add source menu picked.
type AddMsg struct {
	// Kind is the kind, as the accounts manager names it, such as jellyfin.
	Kind string
}

// EditAskMsg asks the caller for the edit dialog of a source, or for the Settings view's
// Library section for the local files.
type EditAskMsg struct {
	// Key is the key of the source.
	Key string
}

// ChangedMsg tells the caller that the source list changed: a source joined or left search, or
// was removed. The search asks the new list from its next query.
type ChangedMsg struct {
	// Switched reports whether the active source changed, because the removed source was
	// active. The caller then lists the new active source.
	Switched bool
}

// SearchMsg delivers the outcome of putting a source in search or leaving it out. It comes from
// the view's own change or from a change the caller made elsewhere, such as a gofi source
// command.
type SearchMsg struct {
	// Err is the change's failure, or nil.
	Err error
	// Key is the key of the source.
	Key string
	// On reports whether the source was put in search.
	On bool
}

// detailsMsg delivers the details the cards show.
type detailsMsg struct {
	// err is why the details could not be read, or nil.
	err error
	// details are the details.
	details details
}

// testedMsg delivers the outcome of testing a source.
type testedMsg struct {
	// err is the test's failure, or nil.
	err error
	// key is the key of the source.
	key string
	// tested is what the test read of the source's account, the zero Tested on a failure.
	tested source.Tested
}

// removedMsg delivers the outcome of removing a source.
type removedMsg struct {
	// err is the removal's failure, or nil.
	err error
	// key is the key of the source.
	key string
}

// Open reads the details the cards show, as the view opens.
//
// Returns:
//   - tea.Cmd: the command that reads them and delivers them to Update.
func (s *State) Open() tea.Cmd {
	deps := s.deps

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		read, err := readDetails(ctx, &deps)

		return detailsMsg{err: err, details: read}
	})
}

// Update takes in the outcome of one of the view's calls. A failed call is logged and changes
// nothing. A test sets the source's status. A change of search or a removal changes the source
// list, and tells the caller so. Once credentials go to another store, the view reads its details
// again.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command delivering a [ChangedMsg] when the source list changed, or nil.
//   - bool: whether the message was the view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case detailsMsg:
		s.landDetails(&msg)

		return nil, true
	case testedMsg:
		s.landTest(&msg)

		return nil, true
	case SearchMsg:
		return s.landSearch(&msg), true
	case view.StoreChangedMsg:
		return s.Open(), true
	case removedMsg:
		return s.landRemoval(&msg), true
	default:
		return nil, false
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// sources is the source side of the Playlists view's pickers. Its source menu offers the sources
// that keep playlists, each with its playlist count, and a pick or a step lists another of them
// in the view alone, apart from the active source the other tabs list.
type sources struct {
	// state is the view.
	state *State
}

// The Playlists view's sources serve its pickers.
var _ view.Sources = sources{state: nil}

// Choices returns the sources that keep playlists, in the source menu's order.
//
// Returns:
//   - []view.Choice: the sources.
func (o sources) Choices() []view.Choice {
	listed := o.state.deps.Sources()
	choices := make([]view.Choice, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		choices = append(choices, view.Choice{
			Key: src.Key, Name: src.Name, Host: "", Count: src.Count, Status: src.Status, Counted: src.Counted,
		})
	}

	return choices
}

// Choose lists the source with key.
//
// Parameters:
//   - key: the source.
//
// Returns:
//   - tea.Cmd: the commands for its first pages, or nil when the view lists it already.
func (o sources) Choose(key string) tea.Cmd {
	return o.state.Choose(key)
}

// Listed returns the key of the source the view lists.
//
// Returns:
//   - string: the key, or "" before the view first opens.
func (o sources) Listed() string {
	return o.state.key
}

// Step lists the source by places after the one listed, or before it for a negative by.
//
// Parameters:
//   - by: the places.
//
// Returns:
//   - tea.Cmd: the commands for its first pages, or nil.
func (o sources) Step(by int) tea.Cmd {
	return o.state.Step(by)
}

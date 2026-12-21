// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
)

// Sources is the Sources view as the Sources section reads it.
//
// It holds the sources it shows and how their cards say they are. It also takes the change of a
// source's search, which its admin makes.
type Sources interface {
	// Sources returns every source the cards show, in display order.
	Sources() []sourcecard.Source
	// Badge returns the mark, the word, and the color a source's card shows its status with.
	Badge(src *sourcecard.Source) sourcecard.Badge
	// ToggleSearch puts the source with key in search or leaves it out.
	ToggleSearch(key string) tea.Cmd
}

// State is the Sources section, which lists the sources of the Sources view.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// listed is the Sources view, or nil for a TUI that has none.
	listed Sources
}

// New returns the Sources section.
//
// Parameters:
//   - listed: the Sources view, or nil to list no source.
//
// Returns:
//   - *State: the section.
func New(listed Sources) *State {
	return &State{listed: listed}
}

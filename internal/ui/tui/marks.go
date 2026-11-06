// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
)

// loadMarks asks the favorites two questions:
//   - which of the rows the part the main panel shows holds are favorites, for the rows not asked
//     about yet. The rows of the parts out of sight are asked about once they show.
//   - whether the current item is one, when that was not asked yet.
//
// Returns:
//   - tea.Cmd: the questions, or nil when gofi keeps no favorites or nothing is left to ask.
func (m *Model) loadMarks() tea.Cmd {
	lib := m.opts.Favorites
	if lib == nil {
		return nil
	}

	marks := &m.view.marks

	return tea.Batch(marks.Ask(lib, m.view.marked(), m.run), marks.AskPlaying(lib, &m.state, m.run))
}

// marked returns the keys of the rows the part the main panel shows holds that show a favorite's
// mark, as the part's [tuiview.View.Marked] gives them.
//
// Returns:
//   - []favorites.Key: the keys, perhaps with some twice, or none while no part shows.
func (vw *view) marked() []favorites.Key {
	part := vw.shownPart()
	if part == nil {
		return nil
	}

	return part.Marked(nil)
}

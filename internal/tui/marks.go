// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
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

	shown := &m.view.marks

	return tea.Batch(shown.Ask(lib, m.view.marked(), m.run), shown.AskPlaying(lib, &m.state, m.run))
}

// marked returns the keys of the rows the part the main panel shows holds that show a favorite's
// mark, as the part's [panelview.View.Marked] gives them.
//
// Returns:
//   - []favorites.Key: the keys, perhaps with some twice, or none while no part shows.
func (vw *view) marked() []favorites.Key {
	part := vw.cover.ShownPart()
	if part == nil {
		return nil
	}

	return part.Marked(nil)
}

// favorites returns the favorites the favorite key and the views' unmark asks change, over the
// model's favorites and stations.
//
// Returns:
//   - *marks.Favorites: the favorites.
func (m *Model) favorites() *marks.Favorites {
	// A model without favorites or stations hands the component none at all.
	var (
		lib  marks.Library
		kept marks.Stations
	)

	if m.opts.Favorites != nil {
		lib = m.opts.Favorites
	}

	if m.opts.Radio.Stations != nil {
		kept = m.opts.Radio.Stations
	}

	return marks.NewFavorites(lib, kept, &m.view.marks, m.run)
}

// toggleFavorite marks the row under the cursor as a favorite, or unmarks it when it is one, as
// the favorite key does.
//
// Returns:
//   - tea.Cmd: the change, or nil while gofi keeps no favorites or the cursor is on no row.
func (m *Model) toggleFavorite() tea.Cmd {
	row, ok := m.actionRow()
	if !ok {
		return nil
	}

	sub := row.Subject()

	return m.favorites().Toggle(&sub, row.Found)
}

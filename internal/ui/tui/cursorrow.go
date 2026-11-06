// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// actionRow returns the row under the cursor of the open view of the compact and full layouts:
// the current item while the Now playing view shows it, a match of the Search view, or a row of
// the open tab.
//
// Returns:
//   - tuiview.Row: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (m *Model) actionRow() (tuiview.Row, bool) {
	vw := &m.view

	switch {
	case vw.nowPlaying.Open:
		return playingRow(&m.state)
	case vw.settings != nil, vw.welcome != nil:
		return tuiview.Row{}, false
	case vw.search.Showing():
		return vw.search.Focused()
	default:
		return vw.tabRow()
	}
}

// tabRow returns the row under the cursor of the open tab of the compact and full layouts.
//
// Returns:
//   - tuiview.Row: the row.
//   - bool: whether the cursor is on a row the keys act on.
func (vw *view) tabRow() (tuiview.Row, bool) {
	spec := vw.spec(vw.tab)
	if spec.part != nil {
		return spec.part.Focused()
	}

	if row := spec.row; row != nil {
		return row(vw)
	}

	return tuiview.Row{}, false
}

// playingRow returns the current item as the row the keys act on: its station for a radio
// stream, or its track.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - tuiview.Row: the row.
//   - bool: whether an item is current.
func playingRow(st *playback.State) (tuiview.Row, bool) {
	item, _ := st.CurrentItem()
	if item.Source == "" {
		return tuiview.Row{}, false
	}

	return tuiview.ItemRow(&item), true
}

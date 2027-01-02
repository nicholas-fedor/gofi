// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// OpenMenu opens a context menu as the menu key asks. It opens at the zone of the frame on screen
// that target picks. Where no zone is the target, it opens the view's own menu at the main panel's
// top left. It does nothing in the mini layout.
//
// Parameters:
//   - target: reports whether a zone's tag is the target, or nil for none.
//
// Returns:
//   - tea.Cmd: what moving the cursor to the row started, or nil.
func (m *Mouse) OpenMenu(target func(tag any) bool) tea.Cmd {
	width, height := m.size()
	if !layout.Browses(layout.For(width, height)) {
		return nil
	}

	if target != nil {
		for _, zone := range slices.Backward(m.zones) {
			if target(zone.Tag) {
				return m.contextAt(zone.Cells.Col+1, zone.Cells.Row, zone.Tag)
			}
		}
	}

	main := layout.MainPanel(width, height)

	return m.contextAt(main.Col+1, main.Row+1, view.BackgroundZone{})
}

// contextAt opens the context menu of a zone at a cell. That is an Up next entry's, a row's of the
// view the main panel shows, or the view's own menu for a cell of the main panel that is in no
// zone.
//
// It closes the Add to playlist menu or a context menu already open first. While a view's menu, the
// help overlay, or a dialog is open, it does nothing. It gives the focus to the panel the cell lies
// in.
//
// Parameters:
//   - col: the cell's column, where the menu opens.
//   - row: the cell's row.
//   - tag: the tag of the zone at the cell, or nil for none.
//
// Returns:
//   - tea.Cmd: what moving the cursor to the row started, or nil.
func (m *Mouse) contextAt(col, row int, tag any) tea.Cmd {
	width, height := m.size()
	if m.help.Open || m.dialogs.Holds(width, height) || m.panel.Cover().Menu() != nil {
		return nil
	}

	m.panel.CloseMenus()
	m.focus(col, row, tag)

	if m.zoneContext(tag, col, row) {
		return nil
	}

	return m.panel.ContextClick(m.inPanel(tag, col, row), col, row)
}

// rightClick opens the context menu of the zone a right click hit, at the pointer.
//
// Parameters:
//   - at: where the press came.
//
// Returns:
//   - tea.Cmd: what moving the cursor to the row started, or nil.
func (m *Mouse) rightClick(at tea.Mouse) tea.Cmd {
	zone, _ := m.zones.At(at.X, at.Y)

	return m.contextAt(at.X, at.Y, zone.Tag)
}

// zoneContext opens the context menu of a zone of the chrome a right click hit:
//   - an entry of the Up next panel, with the queue's entries and the shared entries for its item.
//   - a player's title, artist, or album, with the menu of what plays and Open Now playing first
//     among its places while that view is closed.
//
// Parameters:
//   - tag: the tag of the zone the right click hit, or nil.
//   - col: the pointer's column.
//   - row: the pointer's row.
//
// Returns:
//   - bool: whether the zone is one of them.
func (m *Mouse) zoneContext(tag any, col, row int) bool {
	st := m.state()

	switch zone := tag.(type) {
	case upnext.PanelZone:
		item, at, queued := m.upNext.Context(st, zone.ID)
		if queued {
			focused := view.ItemRow(&item)
			own := view.ContextMenu{Title: focused.Title(), Entries: view.QueueEntries(at, len(st.Queue)), Places: nil}
			press := func(key string) (tea.Cmd, bool) {
				// An entry that left the queue while its menu was open takes no key. The cursor would
				// be on the entry now in its place.
				if _, _, still := m.upNext.Context(m.state(), zone.ID); !still {
					return nil, true
				}

				_, height := m.size()

				return m.upNext.FocusKey(key, height, m.state())
			}

			m.panel.OpenContext(own, []view.Row{focused}, press, col, row)
		}
	case player.NowViewZone, player.ArtistZone, player.AlbumZone:
		own, focused, playing := view.PlayingMenu(st)
		if !playing {
			return true
		}

		if !m.panel.Cover().NowPlaying().Showing() {
			open := menu.ContextItem{
				Ask: view.OpenNowPlayingMsg{}, Label: caption.OpenNowPlayingLabel, Key: keymap.NowPlaying,
			}

			own.Places = append([]menu.ContextItem{open}, own.Places...)
		}

		press := func(key string) (tea.Cmd, bool) { return m.key(key), true }

		m.panel.OpenContext(own, []view.Row{focused}, press, col, row)
	default:
		return false
	}

	return true
}

// inPanel returns the tag of the zone at a cell, or [view.BackgroundZone] for a cell of the main
// panel that is in no zone. The view then handles a right click or the wheel there as one on its
// background.
//
// Parameters:
//   - tag: the tag of the zone at the cell, or nil for none.
//   - col: the cell's column.
//   - row: the cell's row.
//
// Returns:
//   - any: the tag, or [view.BackgroundZone] for the main panel's background.
func (m *Mouse) inPanel(tag any, col, row int) any {
	width, height := m.size()

	if tag == nil && layout.Browses(layout.For(width, height)) && layout.MainPanel(width, height).Holds(col, row) {
		return view.BackgroundZone{}
	}

	return tag
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// rightClick opens the context menu of the zone a right click hit, at the pointer: an Up next
// entry's, a row's of the view the main panel shows, or the view's own menu where the main panel
// holds no zone. It closes the Add to playlist menu or a
// context menu already open first. While a view's menu, the help overlay or a
// dialog is open, a right click does nothing. It gives the focus to the panel it hits, as a click
// does.
//
// Parameters:
//   - at: where the press came.
//
// Returns:
//   - tea.Cmd: what moving the cursor to the row started, or nil.
func (m *Mouse) rightClick(at tea.Mouse) tea.Cmd {
	width, height := m.size()
	if m.help.Open || m.dialogs.Holds(width, height) || m.panel.Cover().Menu() != nil {
		return nil
	}

	zone, _ := m.zones.At(at.X, at.Y)

	m.panel.CloseMenus()
	m.focus(at.X, at.Y, zone.Tag)

	if m.zoneContext(zone.Tag, at.X, at.Y) {
		return nil
	}

	tag := zone.Tag
	if tag == nil && layout.Browses(layout.For(width, height)) && layout.MainPanel(width, height).Holds(at.X, at.Y) {
		tag = view.BackgroundZone{}
	}

	return m.panel.ContextClick(tag, at.X, at.Y)
}

// zoneContext opens the context menu of a zone of the chrome a right click hit:
//   - an entry of the Up next panel, with the queue's entries and the shared entries for its item.
//   - a player's title, artist or album, with the menu of what plays and Open Now playing first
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

			m.panel.OpenContext(own, &focused, col, row)
		}
	case player.NowViewZone, player.ArtistZone, player.AlbumZone:
		own, focused, playing := view.PlayingMenu(st)
		if !playing {
			return true
		}

		if !m.panel.Cover().NowPlaying().Showing() {
			open := menu.ContextItem{Ask: nil, Label: caption.OpenNowPlayingLabel, Key: keymap.NowPlaying}

			own.Places = append([]menu.ContextItem{open}, own.Places...)
		}

		m.panel.OpenContext(own, &focused, col, row)
	default:
		return false
	}

	return true
}

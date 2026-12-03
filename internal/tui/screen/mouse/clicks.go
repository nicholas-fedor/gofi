// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/header"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/tabstrip"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// ZoneClick does what a click on a zone of the chrome or of the Add to playlist menu does, as
// enter does on the sidebar's row under its cursor.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) ZoneClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.frameClick(tag); ok {
		return cmd, true
	}

	return m.playerClick(tag)
}

// frameClick does what a click on the header, the tab strip or the sidebar does:
//   - a view's row or tab opens the view, as its number key does.
//   - a source lists it on the Playlists view or as the active source.
//   - Add source opens the add source menu over the Sources view.
//   - Settings opens the Settings view, or closes it while it shows.
//   - the search box opens the Search view with the input in focus.
//   - the help hint opens the help overlay, and a click anywhere on it closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) frameClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case tabstrip.Zone:
		return m.panel.GoTo(view.TabNumber(zone.Number)), true
	case sidebar.ViewZone:
		return m.panel.GoTo(view.TabNumber(zone.Number)), true
	case sidebar.SourceZone:
		return m.panel.PickSource(zone.Index), true
	case sidebar.AddSourceZone:
		return m.panel.OpenAddMenu(m.size()), true
	case sidebar.SettingsZone:
		return m.panel.Cover().ToggleSettings(m.size()), true
	case header.BoxZone:
		m.panel.Cover().FocusSearch()

		return nil, true
	case header.HelpZone:
		m.help.Open = true

		return nil, true
	case help.CloseZone:
		m.help.Open = false

		return nil, true
	default:
		return nil, false
	}
}

// playerClick does what a click on a player, a toast or the Add to playlist menu does:
//   - a control does what its playback key does, wherever the focus is.
//   - the volume mutes, or restores the volume from before the mute, as m does.
//   - the art and the title open the Now playing view, or close it while it shows.
//   - the artist row opens the artist's albums, and the album row the album's detail. Where the
//     TUI does not list their source, they do what the title does.
//   - the next track opens the Queue view.
//   - a row of the mini player's up next list takes the cursor.
//   - a toast is dismissed.
//   - an entry of the menu is chosen, as enter does with the cursor on it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) playerClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case transport.ControlZone:
		return m.key(zone.Key), true
	case transport.VolumeZone:
		return m.keys.Mute(m.state()), true
	case player.NowViewZone, player.ArtistZone, player.AlbumZone:
		if cmd, ok := m.openLink(tag); ok {
			return cmd, true
		}

		m.panel.Cover().ToggleNowPlaying()

		return nil, true
	case player.QueueViewZone:
		return m.panel.GoTo(view.TabQueue), true
	case upnext.RowZone:
		m.upNext.SetCursor(zone.Index)

		return nil, true
	case toast.Zone:
		m.toasts.Dismiss(zone.Index)

		return nil, true
	default:
		return m.panel.AddTo().Click(tag)
	}
}

// openLink opens what a link of a player's info block names: the artist's albums of an artist row,
// or the album's detail of an album row.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the commands that list what opens, or nil.
//   - bool: whether it opens, which it does not for any other zone or on a source the TUI does not
//     list.
func (m *Mouse) openLink(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case player.ArtistZone:
		artist := zone.Artist()

		return m.panel.OpenArtist(&artist)
	case player.AlbumZone:
		album := zone.Album()

		return m.panel.OpenAlbum(&album)
	default:
		return nil, false
	}
}

// toggles reports whether a click on a zone of the chrome turns something on or off, so that a
// double-click on it acts once: Settings, play and pause, shuffle, the mute and the info block,
// which shows and hides the Now playing view or opens its artist or album. The skip controls and
// repeat, which steps through its modes, take every click.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - bool: whether the zone toggles.
func toggles(tag any) bool {
	switch zone := tag.(type) {
	case sidebar.SettingsZone, transport.VolumeZone, player.NowViewZone, player.ArtistZone, player.AlbumZone:
		return true
	case transport.ControlZone:
		return zone.Key == keymap.Space || zone.Key == keymap.Shuffle
	default:
		return false
	}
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

// zoneOpen does what the second click of a double-click on a zone of the chrome does, after the
// first selected it: an entry of the mini player's up next list or of the Up next panel plays, as
// enter does on it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the jump command, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) zoneOpen(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case upnext.RowZone:
		m.upNext.SetCursor(zone.Index)

		return m.upNext.MiniKey(keymap.Enter, m.state()), true
	case upnext.PanelZone:
		return m.upNext.JumpTo(zone.ID), true
	default:
		return nil, false
	}
}

// zoneScroll does what a step of the wheel over a zone of the chrome or of the Add to playlist
// menu does:
//   - the volume turns up for a step up and down for a step down, as + and - do.
//   - the mini player's up next list moves its cursor, as the arrow keys do.
//   - the Up next panel moves its entries one row.
//   - the menu moves its cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) zoneScroll(tag any, key string) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case transport.VolumeZone:
		if key == keymap.Up {
			return m.keys.Volume("+", m.state()), true
		}

		return m.keys.Volume("-", m.state()), true
	case upnext.RowZone:
		return m.upNext.MiniKey(key, m.state()), true
	case upnext.PanelZone:
		m.upNext.Wheel(zone.Rows, key, m.state())

		return nil, true
	default:
		return m.panel.AddToScroll(tag, key)
	}
}

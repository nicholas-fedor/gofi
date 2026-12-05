// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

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

// picker is a view whose rows the user picks several of, which takes a click with ctrl or shift
// held on its rows.
type picker interface {
	// Pick acts on a click with a modifier held, as pick names it, on the zone with tag. It
	// reports false for a zone that holds none of its rows.
	Pick(tag any, pick view.Pick) (tea.Cmd, bool)
}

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

// frameClick does what a click on the tab strip, the sidebar or the header does:
//   - a view's row or tab opens the view, as its number key does.
//   - a built-in list opens its detail on the Playlists view.
//   - a source lists it on the Playlists view or as the active source.
//   - Add source opens the add source menu over the Sources view.
//   - Settings opens the Settings view, or closes it while it shows.
//   - the header's zones go back along the breadcrumb, open the Search view or show the help.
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
	case sidebar.ListZone:
		return m.panel.OpenList(zone.Ref), true
	case sidebar.SourceZone:
		return m.panel.PickSource(zone.Index), true
	case sidebar.AddSourceZone:
		return m.panel.OpenAddMenu(m.size()), true
	case sidebar.SettingsZone:
		return m.panel.Cover().ToggleSettings(m.size()), true
	default:
		return m.headerClick(tag)
	}
}

// headerClick does what a click on the header or the help overlay does:
//   - a part of the breadcrumb before the current place goes back to it.
//   - the search box opens the Search view with the input in focus.
//   - the help hint opens the help overlay, and a click anywhere on it closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) headerClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case header.CrumbZone:
		return m.panel.Back(zone.Up), true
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
//   - a zone of the controls row acts as its control does.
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
	if cmd, ok := m.controlClick(tag); ok {
		return cmd, true
	}

	switch zone := tag.(type) {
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

// middleClick handles a press of the middle button:
//   - over a player it plays or pauses, as space and the tray icon's middle click do.
//   - on a row of the open view it gives the view the focus and adds the row to the queue, as the
//     row's Add to queue entry does.
//
// A dialog that holds the pointer takes the press, and so does an open menu, which is the zone
// under the pointer. The help overlay and the menus over the panel keep it from the rows.
//
// Parameters:
//   - at: where the press came.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func (m *Mouse) middleClick(at tea.Mouse) tea.Cmd {
	width, height := m.size()
	zone, _ := m.zones.At(at.X, at.Y)

	switch {
	case m.dialogs.Holds(width, height):
		return nil
	case onPlayer(zone.Tag):
		cmd, _ := m.keys.Key(keymap.Space, m.state())

		return cmd
	case m.help.Open || m.panel.Cover().Menu() != nil:
		return nil
	default:
		m.panel.CloseMenus()
		m.focus(at.X, at.Y, zone.Tag)

		return m.panel.AddClick(zone.Tag)
	}
}

// controlClick does what a click on a player's controls row does:
//   - a control does what its playback key does, wherever the focus is.
//   - the favorite star marks what plays as a favorite, or unmarks it.
//   - the volume mutes or unmutes, as m does.
//   - the time at the end of the progress turns between the length and the time left.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is one of them.
func (m *Mouse) controlClick(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case transport.ControlZone:
		return m.key(zone.Key), true
	case transport.FavoriteZone:
		return m.panel.FavoritePlaying(m.state()), true
	case transport.VolumeZone:
		return m.keys.Mute(m.state()), true
	case transport.EndZone:
		*m.end = m.end.Toggled()

		return nil, true
	default:
		return nil, false
	}
}

// openLink opens what a link of a player's info block names: the artist's albums of an artist row,
// or the album's detail of an album row, with the cursor on the track that plays.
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
		return m.panel.OpenAlbum(&view.OpenAlbumMsg{Album: zone.Album(), Track: zone.Track})
	default:
		return nil, false
	}
}

// viewClick hands a click to the open dialog or the view whose zone it hit, among the dialogs and
// views that own their zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is a view's.
func (m *Mouse) viewClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.dialogs.Click(tag); ok {
		return cmd, true
	}

	for _, part := range m.panel.Pointers() {
		if cmd, ok := part.Click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// viewPick hands a click with ctrl or shift held to the view whose row it hit, among the views
// whose rows the user picks several of: shift picks a range and ctrl one row. The click starts no
// double-click.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - mod: the modifiers held.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether a view took the click, which is false without ctrl or shift.
func (m *Mouse) viewPick(tag any, mod tea.KeyMod) (tea.Cmd, bool) {
	var pick view.Pick

	switch {
	case mod.Contains(tea.ModShift):
		pick = view.PickRange
	case mod.Contains(tea.ModCtrl):
		pick = view.PickOne
	default:
		return nil, false
	}

	for _, part := range m.panel.Pointers() {
		picks, ok := part.(picker)
		if !ok {
			continue
		}

		if cmd, ok := picks.Pick(tag, pick); ok {
			m.last = nil

			return cmd, true
		}
	}

	return nil, false
}

// toggles reports whether a click on a zone of the chrome turns something on or off, so that a
// double-click on it acts once: Settings, play and pause, shuffle, the favorite star, the mute, the
// time at the end of the progress and the info block, which shows and hides the Now playing view or
// opens its artist or album. The skip controls and repeat, which steps through its modes, take every click.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil.
//
// Returns:
//   - bool: whether the zone toggles.
func toggles(tag any) bool {
	switch zone := tag.(type) {
	case sidebar.SettingsZone, transport.VolumeZone, transport.EndZone, transport.FavoriteZone, player.NowViewZone,
		player.ArtistZone, player.AlbumZone:
		return true
	case transport.ControlZone:
		return zone.Key == keymap.Space || zone.Key == keymap.Shuffle
	default:
		return false
	}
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
//   - the volume turns up 1% for a step up and down 1% for a step down.
//   - the progress bar seeks 5 seconds on for a step up and back for a step down.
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
		return m.keys.Wheel(key, m.state()), true
	case player.SeekZone:
		return m.keys.WheelSeek(key, m.state()), true
	case upnext.RowZone:
		return m.upNext.MiniKey(key, m.state()), true
	case upnext.PanelZone:
		m.upNext.Wheel(zone.Rows, key, m.state())

		return nil, true
	default:
		return m.panel.AddToScroll(tag, key)
	}
}

// onPlayer reports whether a zone belongs to a player: its title, artist, album, progress bar or a
// control of its button row.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: whether the zone is a player's.
func onPlayer(tag any) bool {
	switch tag.(type) {
	case player.SeekZone, player.NowViewZone, player.ArtistZone, player.AlbumZone, player.QueueViewZone,
		transport.ControlZone, transport.VolumeZone, transport.EndZone, transport.FavoriteZone:
		return true
	default:
		return false
	}
}

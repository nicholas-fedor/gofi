// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// sideways is a view whose rows also lie side by side, such as the Artists view's columns or a grid
// of cards. A sideways step of the wheel moves through them.
type sideways interface {
	// ScrollSideways acts on a sideways step of the wheel over the zone with tag, where key is
	// left or right. It reports false for a zone that does not move sideways.
	ScrollSideways(tag any, key string) (tea.Cmd, bool)
}

// mouseWheel handles a step of the wheel over the zone under the pointer, or over the main panel's
// background where no zone lies. An open menu takes the wheel over it and drops it elsewhere.
// While a dialog holds the pointer, the wheel moves through its list when it has one, and does
// nothing else. A sideways step moves only through what lies side by side in a view, such as the
// Artists view's columns.
//
// Parameters:
//   - at: where the wheel turned and which way.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
func (m *Mouse) mouseWheel(at tea.Mouse) tea.Cmd {
	var key string

	switch at.Button {
	case tea.MouseWheelUp:
		key = keymap.Up
	case tea.MouseWheelDown:
		key = keymap.Down
	case tea.MouseWheelLeft:
		return m.sidewaysScroll(at, keymap.Left)
	case tea.MouseWheelRight:
		return m.sidewaysScroll(at, keymap.Right)
	default:
		return nil
	}

	zone, _ := m.zones.At(at.X, at.Y)
	width, height := m.size()
	dialogHolds := m.dialogs.Holds(width, height)
	tag := m.inPanel(zone.Tag, at.X, at.Y)

	if cmd, ok := m.panel.MenuScroll(tag, key); ok {
		return cmd
	}

	if dialogHolds {
		return m.dialogs.Scroll(key, width, height)
	}

	if cmd, ok := m.barWheel(tag, key); ok {
		return cmd
	}

	if cmd, ok := m.zoneScroll(tag, key); ok {
		return cmd
	}

	cmd, _ := m.viewScroll(tag, key)

	return cmd
}

// sidewaysScroll hands a sideways step of the wheel to the view whose zone it turned over, when
// that view has rows side by side. While a dialog holds the pointer or a menu is open, the step
// does nothing.
//
// Parameters:
//   - at: where the wheel turned.
//   - key: keymap.Left for a step left, or keymap.Right for a step right.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
func (m *Mouse) sidewaysScroll(at tea.Mouse, key string) tea.Cmd {
	zone, _ := m.zones.At(at.X, at.Y)

	if m.dialogs.Holds(m.size()) || m.panel.Cover().Menu() != nil {
		return nil
	}

	for _, part := range m.panel.Pointers() {
		across, ok := part.(sideways)
		if !ok {
			continue
		}

		if cmd, ok := across.ScrollSideways(zone.Tag, key); ok {
			return cmd
		}
	}

	return nil
}

// viewScroll passes a step of the wheel to the view whose zone it turned over, among the views
// that handle their own zones.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one a view scrolls.
func (m *Mouse) viewScroll(tag any, key string) (tea.Cmd, bool) {
	for _, part := range m.panel.Pointers() {
		if cmd, ok := part.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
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

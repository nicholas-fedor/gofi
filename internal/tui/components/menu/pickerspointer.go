// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Click acts on a click. While a menu shows, it takes every click: one on an entry chooses it, as
// enter does with the cursor on it, one on the menu's box does nothing, and one anywhere else
// closes the menu. Otherwise a click on a picker opens its menu, as its key does, and a click on
// the favorites toggle turns Favorites only on or off, as F does.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what an entry chosen starts, or nil.
//   - bool: whether the click is the pickers'.
func (p *Pickers) Click(tag any) (tea.Cmd, bool) {
	if p.Menu() {
		return p.menuClick(tag), true
	}

	if _, ok := tag.(favoritesZone); ok && p.offersFavorites() {
		return p.favorites.Toggle(), true
	}

	zone, ok := tag.(pickerZone)
	if !ok || (zone.Menu == sortPicker && p.sorts == nil) {
		return nil, false
	}

	p.open(zone.Menu)

	return nil, true
}

// Hover puts the cursor of the open menu on the entry the pointer is over, so the entry a click
// would choose shows highlighted. A zone that is no entry of the open menu leaves the cursor where
// it is.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (p *Pickers) Hover(tag any) {
	zone, ok := tag.(itemZone)
	if !ok || zone.Menu != p.bar.showing() || zone.Index < 0 || zone.Index >= p.entries() {
		return
	}

	p.bar.point(zone.Index)
}

// Scroll acts on a step of the wheel while a menu shows: over the menu it moves the menu's
// cursor, as the arrow keys do, and elsewhere it does nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for no zone.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: whether a menu shows, which takes every step.
func (p *Pickers) Scroll(tag any, key string) (tea.Cmd, bool) {
	if !p.Menu() {
		return nil, false
	}

	if inMenu(tag) {
		p.bar.key(key, p.entries())
	}

	return nil, true
}

// menuClick acts on a click while a menu shows.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: what the entry chosen starts, or nil.
func (p *Pickers) menuClick(tag any) tea.Cmd {
	switch zone := tag.(type) {
	case itemZone:
		open, entries := p.bar.showing(), p.entries()

		p.bar.point(zone.Index)

		at, _ := p.bar.key(keymap.Enter, entries)
		if at < 0 {
			return nil
		}

		return p.choose(open, at)
	case BoxZone:
		return nil
	default:
		p.bar.Close()

		return nil
	}
}

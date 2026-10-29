// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// CardZone is a card of the Sources view. A click focuses it and a double-click presses the
// button enter presses. The wheel over it moves between the cards.
type CardZone struct {
	// Index is the card's place in the list.
	Index int
}

// ButtonZone is a button on a card of the Sources view, such as Test or Sign in, which a click
// presses.
type ButtonZone struct {
	// Label is the button's label.
	Label string
	// Index is the card's place in the list.
	Index int
}

// RemoveZone is a button of the remove dialog, which a click presses as y and n do.
type RemoveZone struct {
	// Confirm reports whether the button removes the source rather than cancel.
	Confirm bool
}

// Click acts on a click of one of the Sources view's zones:
//   - a card focuses it.
//   - a card's button focuses the card and presses the button.
//   - a button of the remove dialog removes the source or cancels.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the test, the removal, the command delivering a sign-in or edit ask, or nil.
//   - bool: whether the zone is the Sources view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case CardZone:
		s.cursor = zone.Index

		return nil, true
	case ButtonZone:
		s.cursor = zone.Index

		return s.pressButton(zone.Label), true
	case RemoveZone:
		return s.removeClick(zone), true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of a card as enter does. It focuses the card and tests its
// server or asks to sign in to it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a sign-in ask, or nil.
//   - bool: whether the zone is one the Sources view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(CardZone)
	if !ok {
		return nil, false
	}

	s.cursor = zone.Index

	return s.press(), true
}

// Scroll acts on a step of the wheel over a card: it moves between the cards, as the arrow keys
// do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, as the list keys start no command.
//   - bool: whether the zone is one the Sources view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(CardZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key)

	return cmd, true
}

// removeClick takes or cancels the action of the remove dialog, as y and n do. A click while the
// dialog is closed does nothing.
//
// Parameters:
//   - zone: the button.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
func (s *State) removeClick(zone RemoveZone) tea.Cmd {
	if s.removing == "" {
		return nil
	}

	key := keymap.Cancel
	if zone.Confirm {
		key = keymap.Confirm
	}

	cmd, _ := s.removeKey(key)

	return cmd
}

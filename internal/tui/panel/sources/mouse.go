// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"math"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// cardZone is a card of the Sources view. A click focuses it and a double-click presses the
// button enter presses. The wheel over it scrolls the cards.
type cardZone struct {
	// Index is the card's place in the list.
	Index int
}

// buttonZone is a button on a card of the Sources view, such as Test or Sign in, which a click
// presses.
type buttonZone struct {
	// Label is the button's label.
	Label string
	// Index is the card's place in the list.
	Index int
}

// cardsBar names the scrollbar of the Sources view in its [scrollbar.Zone].
type cardsBar struct{}

// addZone is the Add source button in the Sources panel's top border. A click opens the add
// source menu, as n does.
type addZone struct{}

// kindZone is an entry of the add source menu. A click picks its kind, as enter does with the
// cursor on it.
type kindZone struct {
	// Index is the kind's place in the menu.
	Index int
}

// removeZone is a button of the remove dialog, which a click presses as y and n do.
type removeZone struct {
	// Confirm reports whether the button removes the source rather than cancel.
	Confirm bool
}

// Click acts on a click of one of the Sources view's zones:
//   - a card focuses it.
//   - a card's button focuses the card and presses the button.
//   - the Add source button opens the add source menu.
//   - a button of the remove dialog removes the source or cancels.
//
// While the add source menu shows, it takes every click. While the remove dialog shows, the
// clicks outside it do nothing.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the test, the removal, the command delivering a sign-in or edit ask, or nil.
//   - bool: whether the zone is the Sources view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch {
	case s.menuOpen():
		return s.menuClick(tag), true
	case s.removeOpen() && !holds(tag):
		return nil, true
	default:
	}

	switch zone := tag.(type) {
	case addZone:
		s.OpenMenu()

		return nil, true
	case cardZone:
		s.cursor = zone.Index

		return nil, true
	case buttonZone:
		s.cursor = zone.Index

		return s.pressButton(zone.Label), true
	case removeZone:
		return s.removeClick(zone), true
	default:
		return nil, false
	}
}

// Hover puts the cursor of the open add source menu on the kind the pointer is over.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (s *State) Hover(tag any) {
	if zone, ok := tag.(kindZone); ok && s.menuOpen() {
		s.adding.cursor = zone.Index
	}
}

// Context acts on a right click of a source card: it selects the card, as a click does, and gives
// the source's name and the entries of its context menu. They are the card's buttons, Test,
// Sign in…, Edit… and Remove… as the card shows them, then Include in search or Leave out of
// search. A server with an address ends with Copy address.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the source's name and the view's own entries of its menu.
//   - tea.Cmd: nil, as selecting a card starts no command.
//   - bool: whether the zone is a card's while no menu or question shows.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if s.menuOpen() || s.removeOpen() {
		return view.ContextMenu{}, nil, false
	}

	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	switch zone := tag.(type) {
	case cardZone:
		s.cursor = zone.Index
	case buttonZone:
		s.cursor = zone.Index
	default:
		return view.ContextMenu{}, nil, false
	}

	src, ok := s.focusedSource()
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	entries := buttonEntries(s.cards()[s.cursor].Buttons, src.Key)

	search := menu.ContextItem{Ask: nil, Label: caption.IncludeInSearchLabel, Key: keymap.InSearch}
	if src.InSearch {
		search.Label = caption.LeaveOutOfSearchLabel
	}

	entries = append(entries, search)

	if address := s.details.servers[src.Key].URL; address != "" {
		entries = append(entries, view.CopyAddressEntry(address))
	}

	return view.ContextMenu{Title: src.Name, Entries: entries, Places: nil}, nil, true
}

// CursorZone returns the tag of the card in focus, whose menu the menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	if _, ok := s.focusedSource(); !ok {
		return nil
	}

	return cardZone{Index: s.cursor}
}

// DoubleClick acts on a double-click of a card as enter does. It focuses the card and tests its
// server or asks to sign in to it. While the add source menu or the remove dialog shows, it does
// nothing.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the test, the command delivering a sign-in ask, or nil.
//   - bool: whether the zone is one the Sources view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	if s.Menu() {
		return nil, true
	}

	zone, ok := tag.(cardZone)
	if !ok {
		return nil, false
	}

	s.cursor = zone.Index

	return s.press(), true
}

// Scroll acts on a step of the wheel over a card or the blank part of the panel around the cards.
// It scrolls the cards one card and leaves the cursor on its card. Over the open add source menu,
// it moves the menu's cursor. While the menu or the remove dialog shows, a step elsewhere does
// nothing.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since scrolling starts nothing.
//   - bool: whether the zone is one the Sources view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	switch {
	case s.menuOpen():
		if inMenu(tag) {
			s.menuKey(key)
		}

		return nil, true
	case s.removeOpen():
		return nil, true
	default:
	}

	switch tag.(type) {
	case cardZone, view.BackgroundZone:
	default:
		return nil, false
	}

	count := len(s.deps.Lineup.Sources())
	first := s.top(s.visible, count)

	switch key {
	case keymap.Up:
		s.hold(first-1, count)
	case keymap.Down:
		s.hold(first+1, count)
	default:
		// Only up and down scroll the cards.
	}

	return nil, true
}

// ScrollTo shows the cards from the one nearest the row a press or a drag on the Sources view's
// scrollbar asks for. The cursor stays on its card.
//
// Parameters:
//   - to: the window, in rows of the cards.
//
// Returns:
//   - tea.Cmd: nil, since scrolling starts nothing.
//   - bool: whether the scrollbar is the Sources view's.
func (s *State) ScrollTo(to scrollbar.To) (tea.Cmd, bool) {
	if _, ok := to.ID.(cardsBar); !ok {
		return nil, false
	}

	s.hold(int(math.Round(float64(to.First)/card.Stride)), len(s.deps.Lineup.Sources()))

	return nil, true
}

// hold shows the cards from one card, within the cards there are, even when the cursor is on none
// of them.
//
// Parameters:
//   - first: the first card to show.
//   - count: how many cards there are.
func (s *State) hold(first, count int) {
	s.first, s.free = max(min(first, count-s.visible), 0), true
}

// menuClick acts on a click while the add source menu is open. An entry picks its kind, a click in
// the menu's box does nothing, and a click anywhere else closes the menu.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the command asking for the picked kind's add flow, or nil.
func (s *State) menuClick(tag any) tea.Cmd {
	switch zone := tag.(type) {
	case kindZone:
		s.adding.cursor = zone.Index

		return s.menuKey(keymap.Enter)
	case menu.BoxZone:
		return nil
	default:
		s.closeMenu()

		return nil
	}
}

// background returns the Sources view's own menu, for a right click where no card lies: Add
// source, which opens the add source menu as n does.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	return view.ContextMenu{Title: Title, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.AddSourceLabel, Key: keymap.New},
	}, Places: nil}
}

// buttonEntries returns the context menu entries of a source card's buttons, each naming the key
// that does the same. Sign in… has no key of its own, so it asks for the sign-in itself.
//
// Parameters:
//   - buttons: the card's buttons, from the left.
//   - key: the source's key.
//
// Returns:
//   - []menu.ContextItem: the entries, in the buttons' order.
func buttonEntries(buttons []string, key string) []menu.ContextItem {
	entries := make([]menu.ContextItem, 0, len(buttons))

	for _, button := range buttons {
		switch button {
		case caption.TestCopy:
			entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.TestCopy, Key: keymap.Test})
		case caption.SignInCopy:
			again := ask.AgainMsg{Key: key}

			entries = append(entries, menu.ContextItem{Ask: again, Label: caption.SignInLabel, Key: ""})
		case editButtonCopy:
			entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.EditLabel, Key: keymap.Edit})
		case box.RemoveCopy:
			entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.RemoveAskLabel, Key: keymap.Remove})
		default:
			// A button the menu does not know has no entry.
		}
	}

	return entries
}

// inMenu reports whether a zone belongs to the add source menu: its box or an entry.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: whether it does.
func inMenu(tag any) bool {
	switch tag.(type) {
	case kindZone, menu.BoxZone:
		return true
	default:
		return false
	}
}

// removeClick takes or cancels the action of the remove dialog, as y and n do. A click while the
// dialog is closed does nothing.
//
// Parameters:
//   - zone: the button.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
func (s *State) removeClick(zone removeZone) tea.Cmd {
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

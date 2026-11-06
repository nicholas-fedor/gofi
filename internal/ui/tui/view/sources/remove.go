// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Holds reports whether a zone belongs to the remove dialog: its box or its buttons. While the
// dialog is open, it keeps every click from the zones outside it, as it keeps every key.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the dialog's box and its buttons.
func Holds(tag any) bool {
	switch tag.(type) {
	case dialog.BoxZone, RemoveZone:
		return true
	default:
		return false
	}
}

// Removing reports whether the remove dialog is open. It takes every key but ctrl+c. The menus,
// the help overlay, panel focus and the clicks outside it wait for it. A nil view, as a model
// leaves it before the view is built, shows none.
//
// Returns:
//   - bool: whether the dialog is open.
func (s *State) Removing() bool {
	return s != nil && s.removing != ""
}

// ask opens the remove dialog for the focused card. The local files cannot be removed, so it
// does not open for them. Nor does it open while a change of the source is in flight.
func (s *State) ask() {
	src, ok := s.FocusedSource()
	if !ok || src.Local {
		return
	}

	if _, busy := s.busy[src.Key]; busy {
		return
	}

	s.removing = src.Key
}

// remove removes the source the remove dialog asks about, and closes the dialog.
//
// Returns:
//   - tea.Cmd: the command that removes it and delivers a removedMsg.
func (s *State) remove() tea.Cmd {
	key, accts := s.removing, s.deps.Accounts

	s.removing = ""
	s.busy[key] = struct{}{}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return removedMsg{err: accts.Remove(ctx, key), key: key}
	})
}

// removeKey handles a key press while the remove dialog is open: y or enter removes the
// source, and n or esc closes the dialog. Every other key but ctrl+c waits for the dialog.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: false for ctrl+c only, which the caller handles.
func (s *State) removeKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Confirm, keymap.Enter:
		return s.remove(), true
	case keymap.Cancel, keymap.Esc:
		s.removing = ""

		return nil, true
	case keymap.Quit:
		return nil, false
	default:
		return nil, true
	}
}

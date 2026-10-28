// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import tea "charm.land/bubbletea/v2"

// Pointer is a view as the pointer acts on it: each act names the tag of the zone it hit, and the
// view takes it only for a zone of its own, so the TUI offers each act to its views in turn.
type Pointer interface {
	// Click acts on a click of the zone with tag.
	Click(tag any) (tea.Cmd, bool)
	// DoubleClick acts on a double-click of the zone with tag, such as playing a row.
	DoubleClick(tag any) (tea.Cmd, bool)
	// Scroll acts on a step of the wheel over the zone with tag, where key is the step as a list
	// key, such as down.
	Scroll(tag any, key string) (tea.Cmd, bool)
}

// View is a tab's view as the TUI drives it: the pointer's acts on its zones, and the key presses
// it takes while its tab shows. Each reports whether the view took the act.
//
//nolint:iface // Declared once here for the TUI, which holds the tab views as it.
type View interface {
	Pointer

	// Key acts on a key press, as [tea.KeyPressMsg.String] names it.
	Key(key string) (tea.Cmd, bool)
}

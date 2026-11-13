// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pointers returns the views the pointer acts on, in the order a click, a double-click or a step of
// the wheel is offered to them. The open tab's part comes first, alone of the parts, since the
// parts share zone types such as the source picker's. The order matters where two views draw
// zones of one type, such as the cards of the Albums and Playlists views. A view that takes such
// a zone only while it shows comes after the one that always takes it.
//
// Returns:
//   - []panelview.Pointer: the views.
func (m *Model) pointers() []panelview.Pointer {
	var part []panelview.Pointer

	if open := m.view.spec(m.view.tab).part; open != nil {
		part = append(part, open)
	}

	if m.view.nowPlaying.Showing() {
		part = append(part, m.view.nowPlaying)
	}

	part = append(part, m.view.search)

	if m.view.settings != nil {
		part = append(part, m.view.settings)
	}

	return part
}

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

	cover := m.view.cover

	if open := m.view.tabs.Spec(m.view.tabs.Current()).View; open != nil {
		part = append(part, open)
	}

	if cover.NowPlaying().Showing() {
		part = append(part, cover.NowPlaying())
	}

	part = append(part, cover.Search())

	if settings := cover.Settings(); settings != nil {
		part = append(part, settings)
	}

	return part
}

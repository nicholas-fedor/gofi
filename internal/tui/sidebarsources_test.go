// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// ctrlKey builds the key press for ctrl and a letter.
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

// menuModel builds an 80x24 model over the local files and two servers, with the local files'
// first page loaded.
//
// Returns:
//   - *Model: the model.
//   - []*fakeBrowser: the browsers of the local files and the two servers, in display order.
func menuModel(t *testing.T) (*Model, []*fakeBrowser) {
	t.Helper()

	browsers := []*fakeBrowser{
		listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30), listingBrowser("server:2", 20, 20),
	}

	m, _ := browsingModel(t, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	return m, browsers
}

// plainFrame draws the model's current frame as plain text.
func plainFrame(m *Model) string {
	return draw(m.width, m.height, &m.state, m.regions, m.themes.Palette()).Plain()
}

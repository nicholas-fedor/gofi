// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// addMenu is the state of the add source menu, which hangs under the Sources panel's add source
// button and lists the kinds of source to add.
type addMenu struct {
	// cursor is the position of the highlighted kind.
	cursor int
	// open reports whether the menu shows. While it does, it takes every key press.
	open bool
}

// addKind is one kind of source the add source menu lists.
type addKind struct {
	// name names the kind, such as Jellyfin.
	name string
	// flow is the flow that adds a source of the kind.
	flow serverFlowKind
}

// subsonicKindCopy names Navidrome and the other Subsonic servers in the add source menu, which
// names Jellyfin and Plex servers as the first run's buttons do.
const subsonicKindCopy = "Navidrome / Subsonic"

// addKinds returns the kinds of source the add source menu lists, in the board's order.
//
// Returns:
//   - []addKind: Jellyfin, Navidrome / Subsonic, Plex, SoundCloud and YouTube.
func addKinds() []addKind {
	return []addKind{
		{name: jellyfinSourceName, flow: flowJellyfin},
		{name: subsonicKindCopy, flow: flowNavidrome},
		{name: plexSourceName, flow: flowPlex},
		{name: soundcloud.Name, flow: flowSoundCloud},
		{name: youtubeDisplay, flow: flowYouTube},
	}
}

// addButton returns the add source button the Sources panel shows at the right of its top
// border, in the accent fill.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []segment: the button, as the panel's menus.
func addButton(pal *palette) []segment {
	return []segment{
		{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + glyphAdd + " " + addSourceCopy + " "},
	}
}

// drawAddMenu draws the open add source menu under the Sources panel's add source button, as the
// sort menu is drawn, with its right border under the button's last cell.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the Sources panel, including its border.
//   - menu: the menu.
//   - pal: the styles to draw with.
func drawAddMenu(cv *canvas.Canvas, panel *rect, menu *addMenu, pal *palette) {
	if !menu.open {
		return
	}

	plain := pal.style(theme.Text, theme.Surface, false)
	kinds := addKinds()
	rows := make([]menuRow, 0, len(kinds))

	for _, kind := range kinds {
		rows = append(rows, menuRow{
			mark: "", name: kind.name, label: "", markStyle: plain, nameStyle: plain, labelStyle: plain,
		})
	}

	button := addButton(pal)
	end := menusCol(panel, button) + menusWidth(button) - 1
	layout := menuLayout{
		rows: rows, cursor: menu.cursor, inset: sortNameInset, chrome: sortChrome, end: end, labelCells: 0,
		rule: 0,
	}

	drawMenu(cv, panel, end, &layout, pal)
}

// openAddMenu opens the add source menu over the Sources view, with the cursor on its first
// kind. The Sources view opens first when another view shows, as its key opens it, and the main
// panel takes the focus, as it does for every menu. The compact and full layouts alone draw it.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (m *Model) openAddMenu() tea.Cmd {
	if !browses(modeFor(m.width, m.height)) {
		return nil
	}

	cmd := m.goTo(tabSources)

	m.view.closeMenus()

	m.view.focus = focusMain
	m.view.adding = addMenu{cursor: 0, open: true}

	return cmd
}

// addPress handles a key press while the add source menu is open. The movement keys move the
// cursor, enter opens the flow that adds a source of the kind under it, a server's and
// SoundCloud's once the secrets store is open and YouTube's at once, since only its Google
// account keeps credentials, and esc or the add source key closes the menu. The quit keys still
// quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the check of the secrets store, the command the flow starts, tea.Quit for a quit
//     key, or nil.
func (m *Model) addPress(key string) tea.Cmd {
	menu := &m.view.adding
	kinds := addKinds()

	switch key {
	case "q", quitKey:
		return tea.Quit
	case upKey, "k", downKey, "j":
		menu.cursor = moved(menu.cursor, len(kinds), 0, key)
	case enterKey:
		menu.open = false

		flow := serverFlow{form: nil, key: "", kind: kinds[max(min(menu.cursor, len(kinds)-1), 0)].flow}
		if flow.kind == flowYouTube {
			return m.openServerFlow(flow)
		}

		return m.withSecrets(flow)
	case escKey, addSourceKey:
		menu.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// closeMenus closes the source, sort and add source menus, and the menu of Browse's open picker.
func (vw *view) closeMenus() {
	vw.menu.open, vw.sort.open, vw.adding.open, vw.addTo.open = false, false, false, false
	vw.radio.closePicker()
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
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
//   - []style.Segment: the button, as the panel's menus.
func addButton(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{
			Style: pal.Style(theme.AccentFg, theme.Accent, true),
			Text:  " " + style.GlyphAdd + " " + signin.AddSourceCopy + " ",
		},
	}
}

// drawAddMenu draws the open add source menu under the Sources panel's add source button, as the
// sort menu is drawn, with its right border under the button's last cell.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the Sources panel, including its border.
//   - adding: the menu.
//   - pal: the styles to draw with.
func drawAddMenu(cv *canvas.Canvas, panel *layout.Rect, adding *addMenu, pal *style.Palette) {
	if !adding.open {
		return
	}

	plain := pal.Style(theme.Text, theme.Surface, false)
	kinds := addKinds()
	rows := make([]menu.Row, 0, len(kinds))

	for _, kind := range kinds {
		rows = append(rows, menu.Row{
			Mark: "", Name: kind.name, Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain,
		})
	}

	button := addButton(pal)
	end := style.MenusCol(panel, button) + style.MenusWidth(button) - 1
	geometry := menu.Layout{
		BoxTag: menuBoxZone{}, ItemTag: menuItem,
		Rows: rows, Cursor: adding.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: end, LabelCells: 0,
		Rule: 0,
	}

	menu.Draw(cv, panel, end, &geometry, pal)
}

// openAddMenu opens the add source menu over the Sources view, with the cursor on its first
// kind. The Sources view opens first when another view shows, as its key opens it, and the main
// panel takes the focus, as it does for every menu. The compact and full layouts alone draw it.
//
// Returns:
//   - tea.Cmd: the command the Sources view starts as it opens, or nil.
func (m *Model) openAddMenu() tea.Cmd {
	if !layout.Browses(layout.For(m.width, m.height)) {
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
	adding := &m.view.adding
	kinds := addKinds()

	switch key {
	case "q", keymap.Quit:
		return tea.Quit
	case keymap.Up, "k", keymap.Down, "j":
		adding.cursor = paging.Moved(adding.cursor, len(kinds), 0, key)
	case keymap.Enter:
		adding.open = false

		flow := serverFlow{form: nil, key: "", kind: kinds[max(min(adding.cursor, len(kinds)-1), 0)].flow}
		if flow.kind == flowYouTube {
			return m.openServerFlow(flow)
		}

		return m.withSecrets(flow)
	case keymap.Esc, addSourceKey:
		adding.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// closeMenus closes the source, sort and add source menus, and the menu of Browse's open picker.
func (vw *view) closeMenus() {
	vw.menu.open, vw.sort.open, vw.adding.open, vw.addTo.open = false, false, false, false
	vw.browse.ClosePicker()
}

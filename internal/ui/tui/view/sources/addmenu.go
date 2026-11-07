// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

// AddKind is one kind of source the add source menu lists.
type AddKind struct {
	// Name is the kind, as the accounts manager names it, such as jellyfin.
	Name string
	// Label names the kind in the menu, such as Jellyfin.
	Label string
}

// CloseMenu closes the add source menu, if it is open.
func (s *State) CloseMenu() {
	if s.MenuOpen() {
		s.adding.open = false
	}
}

// MenuOpen reports whether the add source menu shows. A nil view, as a model leaves it before
// the view is built, shows none.
//
// Returns:
//   - bool: whether the menu is open.
func (s *State) MenuOpen() bool {
	return s != nil && s.adding.open
}

// OpenMenu opens the add source menu with the cursor on its first kind.
func (s *State) OpenMenu() {
	s.adding = addMenu{cursor: 0, open: true}
}

// menuKey handles a key press while the add source menu is open:
//   - the movement keys move the cursor.
//   - enter closes the menu and picks the kind under it, whose flow the caller opens at once.
//   - esc or the add source key closes the menu.
//
// The quit keys still quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, which asks for the add flow of the kind enter picks,
//     or nil.
func (s *State) menuKey(key string) tea.Cmd {
	kinds := s.deps.Kinds

	switch key {
	case keymap.Close, keymap.Quit:
		return tea.Quit
	case keymap.Up, keymap.ListUp, keymap.Down, keymap.ListDown:
		s.adding.cursor = paging.Moved(s.adding.cursor, len(kinds), 0, key)
	case keymap.Enter:
		s.adding.open = false

		if len(kinds) == 0 {
			return nil
		}

		return view.Ask(view.AddSourceMsg{Kind: kinds[max(min(s.adding.cursor, len(kinds)-1), 0)].Name})
	case keymap.Esc, keymap.New:
		s.adding.open = false
	default:
		// Other keys wait for the menu to close.
	}

	return nil
}

// pick picks the kind at an index of the add source menu and closes the menu, as enter does with
// the cursor on it.
//
// Parameters:
//   - index: the kind's place in the menu.
//
// Returns:
//   - tea.Cmd: the command asking for the kind's add flow, or nil.
func (s *State) pick(index int) tea.Cmd {
	s.adding.cursor = index

	return s.menuKey(keymap.Enter)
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
// sort menu is drawn. Its right border is under the button's last cell.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the Sources panel, including its border.
//   - adding: the menu.
//   - kinds: the kinds the menu lists.
//   - pal: the styles to draw with.
func drawAddMenu(
	cv *canvas.Canvas, panel *layout.Rect, adding *addMenu, kinds []AddKind, pal *style.Palette,
) {
	if !adding.open {
		return
	}

	plain := pal.Style(theme.Text, theme.Surface, false)
	rows := make([]menu.Row, 0, len(kinds))

	for _, kind := range kinds {
		rows = append(rows, menu.Row{
			Mark: "", Name: kind.Label, Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain,
		})
	}

	button := addButton(pal)
	end := style.MenusCol(panel, button) + style.MenusWidth(button) - 1
	geometry := menu.Layout{
		BoxTag: menu.BoxZone{}, ItemTag: func(index int) any { return KindZone{Index: index} },
		Rows: rows, Cursor: adding.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: end, LabelCells: 0,
		Rule: 0,
	}

	menu.Draw(cv, panel, end, &geometry, pal)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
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

// helpTitle heads the view's keys in the help overlay.
const helpTitle = "SOURCES"

// CloseMenu closes the add source menu, if it is open.
func (s *State) CloseMenu() {
	if s.MenuOpen() {
		s.adding.open = false
	}
}

// Key handles a key press: the keys of the add source menu while it shows, moving between the
// cards, the keys of the focused card, and the keys of the remove dialog while it is open. n opens
// the add source menu. The dialog takes every key but ctrl+c.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle. Other keys are left to the caller.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.MenuOpen() {
		return s.menuKey(key), true
	}

	if s.removing != "" {
		return s.removeKey(key)
	}

	// The page keys go to the first card and the last.
	if paging.Moves(key) {
		count := len(s.deps.Lineup.Sources())

		s.cursor = paging.Moved(s.cursor, count, count, key)

		return nil, true
	}

	return s.cardKey(key)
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

// cardKey handles a key of the focused card, or n, which opens the add source menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle.
func (s *State) cardKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.New:
		s.OpenMenu()

		return nil, true
	case keymap.Edit:
		return s.pressButton(editButtonCopy), true
	case keymap.Test:
		return s.testFocused(), true
	case keymap.InSearch:
		return s.toggle(), true
	case keymap.Remove:
		s.ask()

		return nil, true
	case keymap.Enter:
		return s.press(), true
	default:
		return nil, false
	}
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

		return ask.Ask(ask.AddSourceMsg{Kind: kinds[max(min(s.adding.cursor, len(kinds)-1), 0)].Name})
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

// Help returns the group of keys the help overlay names for the Sources view, in the order its
// key line names them.
//
// Returns:
//   - help.Group: the SOURCES group.
func Help() help.Group {
	return help.Group{Title: helpTitle, Entries: keyEntries()}
}

// keyEntries returns the view keys and what each does, in the order the key line and the help
// overlay name them.
//
// Returns:
//   - []help.Entry: the keys.
func keyEntries() []help.Entry {
	return []help.Entry{
		{Caps: keymap.New, Text: "add", Keys: []string{keymap.New}},
		{Caps: keymap.Edit, Text: "edit", Keys: []string{keymap.Edit}},
		{Caps: keymap.Test, Text: "test", Keys: []string{keymap.Test}},
		{Caps: keymap.InSearch, Text: "in search", Keys: []string{keymap.InSearch}},
		{Caps: keymap.Remove, Text: "remove", Keys: []string{keymap.Remove}},
	}
}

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
	case box.Zone, RemoveZone:
		return true
	default:
		return false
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
			Text:  " " + style.GlyphAdd + " " + caption.AddSourceLabel + " ",
		},
	}
}

// drawAddMenu draws the open add source menu under the Sources panel's add source button, as the
// sort menu is drawn. Its right border is under the button's last cell.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the Sources panel, including its border.
//   - adding: the menu.
//   - kinds: the kinds the menu lists.
//   - pal: the styles to draw with.
func drawAddMenu(
	cv *canvas.Canvas, area *layout.Rect, adding *addMenu, kinds []AddKind, pal *style.Palette,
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
	end := style.MenusCol(area, button) + style.MenusWidth(button) - 1
	geometry := menu.Layout{
		BoxTag: menu.BoxZone{}, ItemTag: func(index int) any { return KindZone{Index: index} },
		Rows: rows, Cursor: adding.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: end, LabelCells: 0,
		Rule: 0,
	}

	menu.Draw(cv, area, end, &geometry, pal)
}

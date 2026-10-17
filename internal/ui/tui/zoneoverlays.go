// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// menuItemZone is an entry of the open source, sort or add source menu.
type menuItemZone struct {
	// index is the entry's place in the menu.
	index int
}

// menuBoxZone is the box of the open source, sort or add source menu, so a click on its border
// keeps the menu open.
type menuBoxZone struct{}

// toastZone is a toast, which a click dismisses.
type toastZone struct {
	// index is the toast's place in the stack, oldest first.
	index int
}

// dialogButtonZone is a button of a dialog.
type dialogButtonZone struct {
	// confirm reports whether the button takes the dialog's action rather than cancel it.
	confirm bool
}

// searchRowZone is a result row of the Search view.
type searchRowZone struct {
	// pick is the result the row shows.
	pick searchPick
}

// searchGroupZone is a group's header in the Search view.
type searchGroupZone struct {
	// key is the Key of the group's source.
	key string
}

// themeRowZone is a row of the Settings view's theme list.
type themeRowZone struct {
	// index is the theme's place in the list.
	index int
}

// appearanceZone is a choice of the Settings view's Auto, Dark and Light.
type appearanceZone struct {
	// mode is the ui.appearance value the choice stands for.
	mode string
}

// The menus', the toasts', the dialogs', the Search view's and the Settings view's zones take
// clicks, and their lists take double-clicks and the wheel.
var (
	_ clicker  = menuItemZone{index: 0}
	_ scroller = menuItemZone{index: 0}
	_ scroller = menuBoxZone{}
	_ clicker  = toastZone{index: 0}
	_ clicker  = dialogButtonZone{confirm: false}
	_ clicker  = searchRowZone{pick: searchPick{key: "", kind: 0, index: 0}}
	_ opener   = searchRowZone{pick: searchPick{key: "", kind: 0, index: 0}}
	_ scroller = searchRowZone{pick: searchPick{key: "", kind: 0, index: 0}}
	_ clicker  = searchGroupZone{key: ""}
	_ clicker  = themeRowZone{index: 0}
	_ opener   = themeRowZone{index: 0}
	_ scroller = themeRowZone{index: 0}
	_ clicker  = appearanceZone{mode: ""}
)

// menuItem returns the zone of a menu's entry, for the menus to mark their entries with.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's menuItemZone.
func menuItem(index int) any {
	return menuItemZone{index: index}
}

// toastTag returns the zone of a toast, for the stack to mark its toasts with.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - any: the toast's toastZone.
func toastTag(index int) any {
	return toastZone{index: index}
}

// click chooses the entry, as enter does with the cursor on it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the first pages of a newly chosen source or order, or nil.
func (z menuItemZone) click(model *Model) tea.Cmd {
	switch {
	case model.view.menu.open:
		model.view.menu.cursor = z.index

		return model.menuPress(keymap.Enter)
	case model.view.sort.open:
		model.view.sort.cursor = z.index

		return model.sortPress(keymap.Enter)
	case model.view.adding.open:
		model.view.adding.cursor = z.index

		return model.addPress(keymap.Enter)
	case model.view.addTo.open:
		model.view.addTo.cursor = z.index

		return model.addToPress(keymap.Enter)
	case model.view.radio.picking():
		model.view.radio.browse.picker.cursor = z.index

		return model.view.radio.browse.pickKey(keymap.Enter)
	default:
		return nil
	}
}

// scroll moves the menu's cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (menuItemZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.menuKey(key)

	return cmd
}

// scroll moves the menu's cursor, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (menuBoxZone) scroll(model *Model, key string) tea.Cmd {
	cmd, _ := model.menuKey(key)

	return cmd
}

// click dismisses the toast.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z toastZone) click(model *Model) tea.Cmd {
	model.view.toasts.Dismiss(z.index)

	return nil
}

// click takes or cancels the action of the Sources view's remove dialog, as y and n do.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
func (z dialogButtonZone) click(model *Model) tea.Cmd {
	if model.view.sources.removing == "" {
		return nil
	}

	key := keymap.Cancel
	if z.confirm {
		key = keymap.Confirm
	}

	cmd, _ := model.view.sources.dialogKey(key)

	return cmd
}

// click moves the focus to the results and selects the row.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z searchRowZone) click(model *Model) tea.Cmd {
	model.view.search.cursor = z.pick
	model.view.search.follow()

	model.view.typing = false

	return nil
}

// open plays or opens the result, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command enter starts on the result, or nil.
func (z searchRowZone) open(model *Model) tea.Cmd {
	z.click(model)

	return model.searchEnter()
}

// scroll moves the focus to the results and the cursor across them, as the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (searchRowZone) scroll(model *Model, key string) tea.Cmd {
	model.view.typing = false
	model.view.search.move(key)

	return nil
}

// click searches the group's source alone, as its see all does, or every source again while
// one source is searched.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that starts the search in the new scope, or nil.
func (z searchGroupZone) click(model *Model) tea.Cmd {
	search := model.view.search
	if search.scope != "" {
		return search.setScope("")
	}

	return search.setScope(z.key)
}

// click moves the focus to the theme list and previews the theme, as moving the cursor to it
// does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (z themeRowZone) click(model *Model) tea.Cmd {
	if model.view.settings != nil {
		model.view.settings.point(z.index)
	}

	return nil
}

// open keeps the theme, as enter does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the write of the kept theme, or nil.
func (z themeRowZone) open(model *Model) tea.Cmd {
	if model.view.settings == nil {
		return nil
	}

	model.view.settings.point(z.index)

	return model.view.settings.keep()
}

// scroll moves the focus to the theme list and its cursor, previewing the theme under it, as
// the arrow keys do.
//
// Parameters:
//   - model: the model.
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - tea.Cmd: nil.
func (themeRowZone) scroll(model *Model, key string) tea.Cmd {
	if model.view.settings != nil {
		model.view.settings.focus, model.view.settings.listFocus = focusThemes, false
		model.view.settings.themeKey(key)
	}

	return nil
}

// click moves the focus to the choice and previews the appearance, as the arrow keys do there.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the terminal background request when auto is chosen, or nil.
func (z appearanceZone) click(model *Model) tea.Cmd {
	if model.view.settings == nil {
		return nil
	}

	model.view.settings.focus, model.view.settings.listFocus = focusAppearance, false

	return model.view.settings.choose(z.mode)
}

// point moves the focus to the theme list and the cursor to a row a click picked, and previews
// its theme, as themeKey does for a row it moves to.
//
// Parameters:
//   - at: the row.
func (s *settingsState) point(at int) {
	s.focus, s.listFocus = focusThemes, false

	if at == s.list.Cursor || at < 0 || at >= len(s.choices) {
		return
	}

	s.list.Cursor = at
	s.list.Offset = s.scroll(s.rows)
	s.pick = s.resolver.pickFor(s.choices[at].theme, s.chosen)
	s.apply(s.pick.name, s.pick.mode)
}

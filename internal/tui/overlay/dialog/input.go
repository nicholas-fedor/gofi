// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Holds reports whether a dialog shows over the screen or beneath the others, in a layout that
// draws them.
//
// The zones beneath the dialog on top then take no mouse input.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a dialog takes the mouse.
func (h *Host) Holds(width, height int) bool {
	return h.shows(width, height) || (layout.Browses(layout.For(width, height)) && h.beneath != nil)
}

// Takes reports whether a click on a zone goes to the dialog on top.
//
// The dialog on top is the dialog open over the screen, or the one beneath the others when no
// dialog shows over it. A dialog's box takes the click and does nothing with it.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: whether the click goes to the dialog on top.
func (h *Host) Takes(tag any) bool {
	switch tag.(type) {
	case box.Zone:
		return true
	case ControlZone, EditorZone:
		return h.dialog != nil
	case BeneathZone:
		return h.dialog == nil
	default:
		return false
	}
}

// Key hands a key press to the dialog open over the screen, or to the dialog beneath it when no
// dialog shows over it.
//
// The dialog beneath it is the first run's Welcome dialog. Neither takes ctrl+c.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a dialog took the key.
func (h *Host) Key(key, text string, width, height int) (tea.Cmd, bool) {
	switch {
	case key == keymap.Quit:
		return nil, false
	case h.shows(width, height):
		cmd, closed := h.dialog.Key(key, text)
		if closed {
			h.close()
		}

		return cmd, true
	case h.beneath != nil:
		cmd, closed := h.beneath.Key(key, text)
		if closed {
			h.closeBeneath()
		}

		return cmd, true
	default:
		return nil, false
	}
}

// Paste hands pasted text to the dialog open over the screen, or to the dialog beneath it when no
// dialog shows over it.
//
// Parameters:
//   - text: the pasted text.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the paste starts, or nil.
//   - bool: whether a dialog took the paste.
func (h *Host) Paste(text string, width, height int) (tea.Cmd, bool) {
	switch {
	case h.shows(width, height):
		return h.dialog.Paste(text), true
	case h.beneath != nil:
		return h.beneath.Paste(text), true
	default:
		return nil, false
	}
}

// Scroll hands a step of the wheel to the dialog open over the screen, when it has a list the
// wheel moves through.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
func (h *Host) Scroll(key string, width, height int) tea.Cmd {
	if !h.shows(width, height) {
		return nil
	}

	scroller, ok := h.dialog.(Scroller)
	if !ok {
		return nil
	}

	return scroller.Scroll(key)
}

// Hover hands the zone under the pointer to the dialog open over the screen, when it has a menu
// that follows the pointer. The dialog moves its open menu's cursor to the entry the zone is.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil.
func (h *Host) Hover(tag any) {
	control, ok := tag.(ControlZone)
	if !ok {
		return
	}

	if follows, ok := h.dialog.(Hoverer); ok {
		follows.Hover(control.Index)
	}
}

// MenuOpen reports whether the dialog open over the screen shows an open menu that follows the
// pointer, in a layout that draws the dialog.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether such a menu shows.
func (h *Host) MenuOpen(width, height int) bool {
	follows, ok := h.dialog.(Hoverer)

	return ok && h.shows(width, height) && follows.MenuOpen()
}

// Land hands an outcome to the dialog open over the screen, then to the dialog beneath it, whether
// either shows or not.
//
// The dialog that takes it closes when the outcome closes it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether a dialog took the message.
func (h *Host) Land(msg tea.Msg) (tea.Cmd, bool) {
	if h.dialog != nil {
		if cmd, closed, ok := h.dialog.Land(msg); ok {
			if closed {
				h.close()
			}

			return cmd, true
		}
	}

	if h.beneath != nil {
		if cmd, closed, ok := h.beneath.Land(msg); ok {
			if closed {
				h.closeBeneath()
			}

			return cmd, true
		}
	}

	return nil, false
}

// Click hands a click to the dialog whose zone it hit.
//
// It tries these in order:
//   - a control of the dialog open over the screen.
//   - a zone of that dialog's own, such as the theme editor's. A theme editor's zone that lands
//     once the editor closed stays the editor's, so the click does nothing.
//   - a control of the dialog beneath the others.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is a dialog's.
func (h *Host) Click(tag any) (tea.Cmd, bool) {
	if cmd, ok := h.dialogClick(tag); ok {
		return cmd, true
	}

	if tagged, ok := h.dialog.(Tagged); ok {
		if cmd, closed, took := tagged.ClickTag(tag); took {
			if closed {
				h.close()
			}

			return cmd, true
		}
	}

	if _, editor := tag.(EditorZone); editor {
		return nil, true
	}

	return h.beneathClick(tag)
}

// Draw draws the dialog beneath the others and the dialog open over the screen over it, in the
// area the dialogs show over. The screen behind them dims, as it does behind help, while the open
// dialog is not the theme editor, which previews its draft theme on the screen. The caret is the
// open dialog's, as the keys go to it.
//
// In the full layout that is every row above the player. In the compact layout it is the inside of
// the main panel. Each is fitted to the area as [box.DrawFitted] fits it. An [OverPanel] dialog
// shows over the main panel of the full layout instead.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pal: the styles to draw with.
func (h *Host) Draw(cv *canvas.Canvas, pal *style.Palette) {
	area := Area(cv.Width(), cv.Height())

	if _, editing := h.Draft(); !editing && (h.beneath != nil || h.shows(cv.Width(), cv.Height())) {
		cv.Restyle(pal.Dimmer())
	}

	if h.beneath != nil {
		box.DrawFitted(cv, &area, h.beneath, pal)
	}

	if !h.shows(cv.Width(), cv.Height()) {
		return
	}

	if showsOverPanel(h.dialog, layout.For(cv.Width(), cv.Height())) {
		area = layout.MainPanel(cv.Width(), cv.Height())
	}

	cv.DropCaret()
	box.DrawFitted(cv, &area, h.dialog, pal)
}

// shows reports whether the dialog open over the screen shows in a window: in the compact and full
// layouts, or only in the full layout for a [FullOnly] dialog.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a dialog is open and shows.
func (h *Host) shows(width, height int) bool {
	if h.dialog == nil {
		return false
	}

	return shows(h.dialog, layout.For(width, height))
}

// dialogClick hands a click to the dialog open over the screen when it hit one of the dialog's
// controls, which focuses the control.
//
// The click presses the control when it is a button, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of a dialog.
func (h *Host) dialogClick(tag any) (tea.Cmd, bool) {
	control, ok := tag.(ControlZone)
	if !ok {
		return nil, false
	}

	return clickOn(h.dialog, control.Index, h.close), true
}

// beneathClick hands a click to the dialog beneath the others when it hit one of that dialog's
// controls, which focuses the control.
//
// The click presses the control when it is not a field, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of the dialog beneath the others.
func (h *Host) beneathClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(BeneathZone)
	if !ok {
		return nil, false
	}

	return clickOn(h.beneath, zone.Index, h.closeBeneath), true
}

// clickOn hands a click on one of its controls to a dialog, and closes the dialog when the click
// does.
//
// Parameters:
//   - open: the dialog, or nil once it closed, which takes no click.
//   - index: the control's place in the dialog's focus order.
//   - closeDialog: closes the dialog.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func clickOn(open Dialog, index int, closeDialog func()) tea.Cmd {
	if open == nil {
		return nil
	}

	cmd, closed := open.Click(index)
	if closed {
		closeDialog()
	}

	return cmd
}

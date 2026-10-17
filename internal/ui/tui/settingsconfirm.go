// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// settingsConfirm is a confirm dialog the Settings view opens as a flow dialog, such as the one
// that asks before a music folder is removed. It looks as the Sources view's remove dialog does:
// its lines of text, then Cancel and its action at its bottom right.
type settingsConfirm struct {
	// confirm takes the dialog's action.
	confirm func() tea.Cmd
	// title is the title in the top border, such as Remove ~/Music.
	title string
	// action names the primary button, such as Remove.
	action string
	// lines are the rows of text.
	lines []confirmLine
	// focus is the button in focus: Cancel, then the action.
	focus focusRing
}

// confirmLine is one row of text of a confirm dialog.
type confirmLine struct {
	// text is the row.
	text string
	// tone colors it, on the surface.
	tone theme.Token
}

// Buttons of a confirm dialog, in focus order.
const (
	// confirmCancelControl is the Cancel button.
	confirmCancelControl = iota
	// confirmActionControl is the action's button.
	confirmActionControl
	// confirmControls is how many controls take focus.
	confirmControls
)

// The Settings view's confirm dialogs are flow dialogs.
var _ flowDialog = (*settingsConfirm)(nil)

// newSettingsConfirm returns a confirm dialog with the focus on its action.
//
// Parameters:
//   - title: the title.
//   - action: the action's button.
//   - lines: the rows of text.
//   - confirm: takes the action.
//
// Returns:
//   - *settingsConfirm: the dialog.
func newSettingsConfirm(title, action string, lines []confirmLine, confirm func() tea.Cmd) *settingsConfirm {
	return &settingsConfirm{
		confirm: confirm, title: title, action: action, lines: lines,
		focus: focusRing{at: confirmActionControl, count: confirmControls},
	}
}

// click presses the button at a place in the focus order.
//
// Parameters:
//   - at: the button's place.
//
// Returns:
//   - tea.Cmd: the action, or nil.
//   - bool: whether the dialog closed.
func (d *settingsConfirm) click(at int) (tea.Cmd, bool) {
	switch at {
	case confirmActionControl:
		return d.confirm(), true
	case confirmCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// draw draws the dialog in the middle of area: its frame and lines as drawConfirm draws them,
// and Cancel and the action, each taking clicks, the one in focus underlined.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *settingsConfirm) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons := buttonWidth(cancelCopy) + dialogButtonGap + buttonWidth(d.action)
	content := max(canvas.Width(d.title)+style.BorderCells, buttons)

	for _, line := range d.lines {
		content = max(content, canvas.Width(line.text))
	}

	width := max(content+dialogInsets, dialogMinWidth)
	box := drawFlowDialog(cv, area, d.title, width, len(d.lines)+dialogChrome, pal)
	textWidth := box.Width - dialogInsets

	for i, line := range d.lines {
		cv.Text(box.Col+dialogInset, box.Row+dialogTextRow+i, canvas.Fit(line.text, textWidth),
			pal.Style(line.tone, theme.Surface, false), textWidth)
	}

	drawButtonRow(cv, &layout.Rect{
		Col: box.Col + dialogInset, Row: box.Row + box.Height - 1 - dialogButtonsUp, Width: textWidth, Height: 1,
	}, nil, []button{
		{
			tag: formZone{index: confirmCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: d.focus.at == confirmCancelControl,
		},
		{
			tag: formZone{index: confirmActionControl}, label: d.action, kind: buttonPrimary,
			focused: d.focus.at == confirmActionControl,
		},
	}, pal)
}

// key handles a key press: y takes the action and n cancels, as in the Sources view's remove
// dialog, enter presses the button in focus, tab and the arrows move the focus, and esc closes
// the dialog.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, unused.
//
// Returns:
//   - tea.Cmd: the action, or nil.
//   - bool: whether the dialog closed.
func (d *settingsConfirm) key(key, _ string) (tea.Cmd, bool) {
	switch key {
	case keymap.Confirm:
		return d.click(confirmActionControl)
	case keymap.Cancel, keymap.Esc:
		return nil, true
	case keymap.Enter:
		return d.click(d.focus.at)
	case keymap.Left, keymap.Right:
		d.focus.next()

		return nil, false
	default:
		d.focus.move(key)

		return nil, false
	}
}

// land takes in no outcome, since the dialog makes no call of its own.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false.
//   - bool: false.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *settingsConfirm) land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *settingsConfirm) paste(string) tea.Cmd { return nil }

// release drops nothing, since the dialog holds nothing that must not outlive it.
func (d *settingsConfirm) release() {}

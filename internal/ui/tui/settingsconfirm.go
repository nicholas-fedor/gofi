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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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
	focus form.Focus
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
var _ dialog.Dialog = (*settingsConfirm)(nil)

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
		focus: form.Focus{At: confirmActionControl, Count: confirmControls},
	}
}

// Click presses the button at a place in the focus order.
//
// Parameters:
//   - at: the button's place.
//
// Returns:
//   - tea.Cmd: the action, or nil.
//   - bool: whether the dialog closed.
func (d *settingsConfirm) Click(at int) (tea.Cmd, bool) {
	switch at {
	case confirmActionControl:
		return d.confirm(), true
	case confirmCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// Draw draws the dialog in the middle of area: its frame and lines as [dialog.DrawConfirm] draws them,
// and Cancel and the action, each taking clicks, the one in focus underlined.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *settingsConfirm) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	buttons := form.ButtonWidth(dialog.CancelCopy) + dialog.ButtonGap + form.ButtonWidth(d.action)
	content := max(canvas.Width(d.title)+style.BorderCells, buttons)

	for _, line := range d.lines {
		content = max(content, canvas.Width(line.text))
	}

	width := max(content+dialog.Insets, dialog.MinWidth)
	box := dialog.DrawBox(cv, area, d.title, width, len(d.lines)+dialog.Chrome, pal)
	textWidth := box.Width - dialog.Insets

	for i, line := range d.lines {
		cv.Text(box.Col+dialog.Inset, box.Row+dialog.TextRow+i, canvas.Fit(line.text, textWidth),
			pal.Style(line.tone, theme.Surface, false), textWidth)
	}

	form.DrawButtonRow(cv, &layout.Rect{
		Col: box.Col + dialog.Inset, Row: box.Row + box.Height - 1 - dialog.ButtonsUp, Width: textWidth, Height: 1,
	}, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: confirmCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == confirmCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: confirmActionControl}, Label: d.action, Kind: form.ButtonPrimary,
			Focused: d.focus.At == confirmActionControl,
		},
	}, pal)
}

// Key handles a key press: y takes the action and n cancels, as in the Sources view's remove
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
func (d *settingsConfirm) Key(key, _ string) (tea.Cmd, bool) {
	switch key {
	case keymap.Confirm:
		return d.Click(confirmActionControl)
	case keymap.Cancel, keymap.Esc:
		return nil, true
	case keymap.Enter:
		return d.Click(d.focus.At)
	case keymap.Left, keymap.Right:
		d.focus.Next()

		return nil, false
	default:
		d.focus.Move(key)

		return nil, false
	}
}

// Land takes in no outcome, since the dialog makes no call of its own.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false.
//   - bool: false.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *settingsConfirm) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *settingsConfirm) Paste(string) tea.Cmd { return nil }

// Release drops nothing, since the dialog holds nothing that must not outlive it.
func (d *settingsConfirm) Release() {}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// themeEditorZone is a control of the theme editor: a field, the appearance choice, a token of
// the list, a stepper's arrow, or a button.
type themeEditorZone struct {
	// control is the control's place in the editor's focus order.
	control int
	// item is the token's place in design order for the list, the appearance's place in the
	// choice, -1 or 1 for a stepper's arrows, or 0.
	item int
}

// The theme editor's controls take clicks.
var _ clicker = themeEditorZone{control: 0, item: 0}

// click presses the editor's control, as press does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func (z themeEditorZone) click(model *Model) tea.Cmd {
	editor, ok := model.view.dialog.(*themeEditor)
	if !ok {
		return nil
	}

	cmd, closed := editor.press(z.control, z.item)
	if closed {
		model.closeDialog()
	}

	return cmd
}

// Key handles a key press. While Discard changes shows, it takes every key. Otherwise esc
// cancels, ctrl+s saves, tab and shift+tab move the focus, and every other key goes to the
// control in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the editor closed.
func (d *themeEditor) Key(key, text string) (tea.Cmd, bool) {
	if d.confirm != nil {
		cmd, closed := d.confirm.Key(key, text)
		if !closed {
			return cmd, false
		}

		return cmd, d.closeConfirm()
	}

	switch key {
	case keymap.Esc:
		return d.cancel()
	case editorSaveKey:
		return d.save(), false
	case keymap.NextFocus:
		d.focusOn((d.focus.At + 1) % editorControls)
	case keymap.PrevFocus:
		d.focusOn((d.focus.At + editorControls - 1) % editorControls)
	default:
		return d.controlKey(key, text)
	}

	return nil, false
}

// Click presses a button of Discard changes, the one dialog of the editor's own that marks its
// buttons as a flow dialog's.
//
// Parameters:
//   - at: the button's place in the confirm's focus order.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed, because Discard was pressed.
func (d *themeEditor) Click(at int) (tea.Cmd, bool) {
	if d.confirm == nil {
		return nil, false
	}

	cmd, closed := d.confirm.Click(at)
	if !closed {
		return cmd, false
	}

	return cmd, d.closeConfirm()
}

// Land takes in the outcome of the save the editor waits for: a saved theme closes the editor,
// a name or an ID another theme took meanwhile says so, and any other failure keeps the editor
// open with its edits, which the model's toast reports.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
//   - bool: whether the message was the editor's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *themeEditor) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case themeSavedMsg:
		d.busy = false

		if msg.err != nil {
			d.status = savedStatus(msg.err)

			return nil, false, true
		}

		return nil, true, true
	default:
		// No other outcome names the editor.
		return nil, false, false
	}
}

// Paste puts pasted text into the field in focus. A color pasted into the hex field paints at
// once.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *themeEditor) Paste(text string) tea.Cmd {
	switch {
	case d.confirm != nil:
	case d.focus.At == editorNameControl:
		d.name.Insert(text)
		d.renamed()
	case d.focus.At == editorHexControl:
		d.hex.Insert(text)
		d.setValue(d.hex.Text())
	default:
		// No other control takes text.
	}

	return nil
}

// Release repaints the screen, which paints again in the theme it painted in before the editor
// opened, unless a save put another in use.
func (d *themeEditor) Release() {
	d.paint()
}

// press focuses a control of the editor and presses it, as a click does: a token of the list
// moves the cursor to it, an appearance is chosen, a stepper's arrow steps it, and Cancel and
// Save act. While Discard changes shows, the editor's own controls take no clicks.
//
// Parameters:
//   - control: the control's place in the focus order.
//   - item: the token, the appearance or the arrow, as themeEditorZone names it.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the editor closed.
func (d *themeEditor) press(control, item int) (tea.Cmd, bool) {
	if d.confirm != nil || control < 0 || control >= editorControls {
		return nil, false
	}

	d.focusOn(control)

	switch control {
	case editorListControl:
		d.moveCursor(item)
	case editorModeControl:
		d.choose(item)
	case editorRedControl, editorGreenControl, editorBlueControl:
		d.nudge(control-editorRedControl, item)
	case editorCancelControl:
		return d.cancel()
	case editorSaveControl:
		return d.save(), false
	default:
		// A click on a field only focuses it.
	}

	return nil, false
}

// cancel closes the editor, or asks first with Discard changes when anything changed.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
func (d *themeEditor) cancel() (tea.Cmd, bool) {
	if !d.changed() {
		return nil, true
	}

	name := d.name.Text()
	if name == "" {
		name = d.startName
	}

	line := name + style.Separator + format.Count(d.changes(), colourCopy, coloursCopy) + changedCopy

	d.confirm = newSettingsConfirm(discardTitle, discardCopy, []confirmLine{{text: line, tone: theme.TextMuted}},
		func() tea.Cmd {
			d.discarded = true

			return nil
		})

	return nil, false
}

// choose picks an appearance by its place in the choice.
//
// Parameters:
//   - at: the place, kept within the choice.
func (d *themeEditor) choose(at int) {
	d.appearance = d.modes[min(max(at, 0), len(d.modes)-1)]
	d.status = form.Status{Text: "", Tone: form.ToneNone}
	d.redraft()
}

// closeConfirm takes in Discard changes closing: Discard closes the editor too, and Cancel goes
// back to it.
//
// Returns:
//   - bool: whether the editor closed.
func (d *themeEditor) closeConfirm() bool {
	d.confirm = nil

	return d.discarded
}

// controlKey handles a key press for the control in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the editor closed.
func (d *themeEditor) controlKey(key, text string) (tea.Cmd, bool) {
	switch d.focus.At {
	case editorNameControl:
		d.fieldKey(&d.name, key, text, d.renamed)
	case editorHexControl:
		d.fieldKey(&d.hex, key, text, func() { d.setValue(d.hex.Text()) })
	case editorModeControl:
		d.modeKey(key)
	case editorListControl:
		d.listKey(key)
	case editorRedControl, editorGreenControl, editorBlueControl:
		d.stepKey(key)
	case editorCancelControl, editorSaveControl:
		if key == keymap.Enter {
			return d.press(d.focus.At, 0)
		}
	default:
		// Every control is listed above.
	}

	return nil, false
}

// fieldKey handles a key press in a field: enter moves the focus to the token list, the cursor
// keys move in the text, and every other key edits it.
//
// Parameters:
//   - field: the field.
//   - key: the key press.
//   - text: the text the key types, or "".
//   - edited: takes in a change of the text.
func (d *themeEditor) fieldKey(field *form.Input, key, text string, edited func()) {
	switch {
	case key == keymap.Enter:
		d.focusOn(editorListControl)
	case field.CursorKey(key):
	case field.Edit(key, text):
		edited()
	default:
		// The key changes nothing.
	}
}

// focusOn moves the focus to a control. The hex field shows the color of the token again as it
// loses focus, dropping text that is no color.
//
// Parameters:
//   - control: the control's place in the focus order.
func (d *themeEditor) focusOn(control int) {
	if d.focus.At == editorHexControl && control != editorHexControl {
		d.syncHex()
	}

	d.focus.At = control
}

// listKey handles a key press while the token list has focus: up and down move between the
// tokens in design order, from the bottom of the first column to the top of the second, left
// and right move to the other column, and enter edits the color in the hex field.
//
// Parameters:
//   - key: the key press.
func (d *themeEditor) listKey(key string) {
	count := len(theme.Tokens())

	switch key {
	case keymap.Up, "k":
		d.moveCursor(d.cursor - 1)
	case keymap.Down, "j":
		d.moveCursor(d.cursor + 1)
	case keymap.Left, "h":
		if d.cursor >= tokenColumnRows {
			d.moveCursor(d.cursor - tokenColumnRows)
		}
	case keymap.Right, "l":
		if d.cursor+tokenColumnRows < count {
			d.moveCursor(d.cursor + tokenColumnRows)
		}
	case keymap.Enter:
		d.focusOn(editorHexControl)
	default:
		// No other key moves in the list.
	}
}

// modeKey handles a key press while the appearance choice has focus: left and right choose the
// appearance beside, and enter moves the focus to the token list.
//
// Parameters:
//   - key: the key press.
func (d *themeEditor) modeKey(key string) {
	at := max(slices.Index(d.modes, d.appearance), 0)

	switch key {
	case keymap.Left, "h":
		d.choose(at - 1)
	case keymap.Right, "l":
		d.choose(at + 1)
	case keymap.Enter:
		d.focusOn(editorListControl)
	default:
		// No other key changes the choice.
	}
}

// renamed takes in a change of the name, which clears a refused save's status line.
func (d *themeEditor) renamed() {
	d.status = form.Status{Text: "", Tone: form.ToneNone}
	d.redraft()
}

// stepKey handles a key press while a stepper has focus: left and right step its channel by
// one, and enter moves the focus to the token list.
//
// Parameters:
//   - key: the key press.
func (d *themeEditor) stepKey(key string) {
	channel := d.focus.At - editorRedControl

	switch key {
	case keymap.Left, "h":
		d.nudge(channel, -1)
	case keymap.Right, "l":
		d.nudge(channel, 1)
	case keymap.Enter:
		d.focusOn(editorListControl)
	default:
		// No other key steps.
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// Key handles a key press. While Discard changes shows, it takes every key. Otherwise:
//   - esc cancels.
//   - ctrl+s saves.
//   - tab and shift+tab move the focus.
//   - every other key goes to the control in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the editor closed.
func (d *editor) Key(key, text string) (tea.Cmd, bool) {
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
	case keymap.Save:
		return d.save(), false
	case keymap.NextFocus:
		d.focusOn((d.focus.At + 1) % controls)
	case keymap.PrevFocus:
		d.focusOn((d.focus.At + controls - 1) % controls)
	default:
		return d.controlKey(key, text)
	}

	return nil, false
}

// Paste puts pasted text into the field in focus. A color pasted into the hex field paints at
// once.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *editor) Paste(text string) tea.Cmd {
	switch {
	case d.confirm != nil:
	case d.focus.At == nameControl:
		d.name.Insert(text)
		d.renamed()
	case d.focus.At == hexControl:
		d.hex.Insert(text)
		d.setValue(d.hex.Text())
	default:
		// No other control takes text.
	}

	return nil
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
func (d *editor) controlKey(key, text string) (tea.Cmd, bool) {
	switch d.focus.At {
	case nameControl:
		d.fieldKey(&d.name, key, text, d.renamed)
	case hexControl:
		d.fieldKey(&d.hex, key, text, func() { d.setValue(d.hex.Text()) })
	case modeControl:
		d.modeKey(key)
	case listControl:
		d.listKey(key)
	case redControl, greenControl, blueControl:
		d.stepKey(key)
	case cancelControl, saveControl:
		if key == keymap.Enter {
			return d.press(d.focus.At, 0)
		}
	default:
		// Every control is listed above.
	}

	return nil, false
}

// fieldKey handles a key press in a field. Enter moves the focus to the token list, the cursor keys
// move in the text, and every other key edits it.
//
// Parameters:
//   - field: the field.
//   - key: the key press.
//   - text: the text the key types, or "".
//   - edited: takes in a change of the text.
func (d *editor) fieldKey(field *form.Input, key, text string, edited func()) {
	switch {
	case key == keymap.Enter:
		d.focusOn(listControl)
	case field.CursorKey(key):
	case field.Edit(key, text):
		edited()
	default:
		// The key changes nothing.
	}
}

// listKey handles a key press while the token list has focus:
//   - up and down move between the tokens in design order, from the bottom of the first column to
//     the top of the second.
//   - left and right move to the other column.
//   - enter edits the color in the hex field.
//
// Parameters:
//   - key: the key press.
func (d *editor) listKey(key string) {
	count := len(theme.Tokens())

	switch key {
	case keymap.Up, keymap.ListUp:
		d.moveCursor(d.cursor - 1)
	case keymap.Down, keymap.ListDown:
		d.moveCursor(d.cursor + 1)
	case keymap.Left, keymap.ListLeft:
		if d.cursor >= tokenColumnRows {
			d.moveCursor(d.cursor - tokenColumnRows)
		}
	case keymap.Right, keymap.ListRight:
		if d.cursor+tokenColumnRows < count {
			d.moveCursor(d.cursor + tokenColumnRows)
		}
	case keymap.Enter:
		d.focusOn(hexControl)
	default:
		// The list ignores the other keys.
	}
}

// modeKey handles a key press while the appearance choice has focus. Left and right choose the
// appearance beside, and enter moves the focus to the token list.
//
// Parameters:
//   - key: the key press.
func (d *editor) modeKey(key string) {
	at := max(slices.Index(d.modes, d.appearance), 0)

	switch key {
	case keymap.Left, keymap.ListLeft:
		d.choose(at - 1)
	case keymap.Right, keymap.ListRight:
		d.choose(at + 1)
	case keymap.Enter:
		d.focusOn(listControl)
	default:
		// The other keys leave the choice as it is.
	}
}

// stepKey handles a key press while a stepper has focus. Left and right step its channel by
// one, and enter moves the focus to the token list.
//
// Parameters:
//   - key: the key press.
func (d *editor) stepKey(key string) {
	channel := d.focus.At - redControl

	switch key {
	case keymap.Left, keymap.ListLeft:
		d.nudge(channel, -1)
	case keymap.Right, keymap.ListRight:
		d.nudge(channel, 1)
	case keymap.Enter:
		d.focusOn(listControl)
	default:
		// No other key steps.
	}
}

// cancel closes the editor, or asks first with Discard changes when anything changed.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed.
func (d *editor) cancel() (tea.Cmd, bool) {
	if !d.Changed() {
		return nil, true
	}

	name := d.name.Text()
	if name == "" {
		name = d.startName
	}

	line := name + style.Separator + format.Count(d.changes(), colourCopy, coloursCopy) + changedCopy

	d.confirm = confirmdialog.New(discardTitle, discardCopy, []confirmdialog.Line{{Text: line, Tone: theme.TextMuted}},
		func() tea.Cmd {
			d.discarded = true

			return nil
		})

	return nil, false
}

// closeConfirm takes in Discard changes closing. Discard closes the editor too, and Cancel goes
// back to it.
//
// Returns:
//   - bool: whether the editor closed.
func (d *editor) closeConfirm() bool {
	d.confirm = nil

	return d.discarded
}

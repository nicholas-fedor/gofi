// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestNewEntry covers a new entry: its copy, its text in the field, and the focus on the field.
func TestNewEntry(t *testing.T) {
	t.Parallel()

	e := NewEntry("Add folder", "Folder", "Add", "~/Music", zoneTag)

	assert.Equal(t, "Add folder", e.Title)
	assert.Equal(t, "Folder", e.Label)
	assert.Equal(t, "Add", e.Action)
	assert.Equal(t, "~/Music", e.Input.Text())
	assert.Equal(t, Focus{At: EntryField, Count: entryControls}, e.Focus)
	assert.Equal(t, Gaps(1), e.Gaps())
}

// TestEntryKey covers the keys an entry takes:
//   - a typed key edits the field and clears the status line.
//   - enter in the field and on the action asks for the action.
//   - enter on Cancel and esc close the dialog.
//   - a key on a button types nothing.
func TestEntryKey(t *testing.T) {
	t.Parallel()

	e := NewEntry("New playlist", "Name", "Create", "", zoneTag)
	e.Status = Status{Text: "Name taken", Tone: ToneFailed}

	assert.Equal(t, PressNone, e.Key("a", "a"))
	assert.Equal(t, "a", e.Input.Text())
	assert.Equal(t, ToneNone, e.Status.Tone, "an edit clears the status line")
	assert.Equal(t, PressAction, e.Key(keymap.Enter, ""))

	assert.Equal(t, PressNone, e.Key(keymap.NextFocus, ""))
	assert.Equal(t, EntryCancel, e.Focus.At)
	assert.Equal(t, PressNone, e.Key("b", "b"))
	assert.Equal(t, "a", e.Input.Text(), "a key on a button types nothing")
	assert.Equal(t, PressCancel, e.Key(keymap.Enter, ""))

	assert.Equal(t, PressNone, e.Key(keymap.NextFocus, ""))
	assert.Equal(t, PressAction, e.Key(keymap.Enter, ""))
	assert.Equal(t, PressCancel, e.Key(keymap.Esc, ""))
}

// TestEntryPaste covers a paste, which goes into the field only while it has focus.
func TestEntryPaste(t *testing.T) {
	t.Parallel()

	e := NewEntry("Add folder", "Folder", "Add", "", zoneTag)
	e.Status = Status{Text: "Enter a folder", Tone: ToneFailed}

	e.Paste("/music")
	assert.Equal(t, "/music", e.Input.Text())
	assert.Equal(t, ToneNone, e.Status.Tone)

	e.Focus.At = EntryAction
	e.Paste("/more")
	assert.Equal(t, "/music", e.Input.Text(), "a paste on a button goes nowhere")
}

// TestEntryClick covers clicks:
//   - on Cancel and on the action, which ask for what they name.
//   - on a place past the controls, which focuses nothing.
//   - on the field, which asks for the action, as enter in it does.
func TestEntryClick(t *testing.T) {
	t.Parallel()

	e := NewEntry("Add folder", "Folder", "Add", "", zoneTag)

	assert.Equal(t, PressCancel, e.Click(EntryCancel))
	assert.Equal(t, PressAction, e.Click(EntryAction))
	assert.Equal(t, EntryAction, e.Focus.At)
	assert.Equal(t, PressNone, e.Click(entryControls))
	assert.Equal(t, PressNone, e.Click(-1))
	assert.Equal(t, EntryAction, e.Focus.At, "a click past the controls focuses nothing")
	assert.Equal(t, PressAction, e.Click(EntryField), "a click on the field acts as enter in it")
	assert.Equal(t, EntryField, e.Focus.At)
}

// zoneTag tags a control's zone with its place in the focus order.
//
// Parameters:
//   - control: the control's place.
//
// Returns:
//   - any: the place.
func zoneTag(control int) any {
	return control
}

// TestEntryDraw covers the zones an entry marks for its controls, each with the tag its dialog
// gives the control.
func TestEntryDraw(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := style.New(themes[0])
	e := NewEntry("Add folder", "Folder", "Add", "", zoneTag)
	cv := canvas.New(120, 36, canvas.Style{})

	e.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 36}, &pal)

	// The box marks a zone of its own, which no control's tag names.
	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		if _, control := zone.Tag.(int); control {
			tags[zone.Tag] = true
		}
	}

	assert.Equal(t, map[any]bool{EntryField: true, EntryCancel: true, EntryAction: true}, tags)
}

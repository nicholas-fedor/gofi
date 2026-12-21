// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestNew covers the dialog as it opens, with an empty path in focus and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newDialog(folderDeps{Check: nil, Keep: nil, Run: nil})

	assert.True(t, d.Input.Empty())
	assert.Equal(t, designtest.Control(t, d, labelCopy), d.Focus.At)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status)

	d.Release()
}

// TestDialogLand covers two messages. A check the dialog no longer waits for is the dialog's and
// is dropped. A message that is no outcome of its own is left alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d, kept := folderRig(t)

	d.gen = 2
	_, closed, ok := d.Land(checkedMsg{err: nil, owner: d, root: "/a", gen: 1})
	assert.True(t, ok, "an old check is the dialog's")
	assert.False(t, closed, "and is dropped")
	assert.Empty(t, *kept)

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestDialogKey covers the focus keys and esc and Cancel closing the dialog. It also covers a
// paste going into the path only while the path has focus.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, designtest.Control(t, d, box.CancelCopy), d.Focus.At)

	d.Paste("ignored")
	assert.True(t, d.Input.Empty(), "the paste reaches no button")

	d.Key("x", "x")
	assert.True(t, d.Input.Empty(), "keys on a button type nothing")

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")
}

// TestDialogDraw covers the dialog drawn in the flow dialogs' style, in the middle of the area
// above the player. It shows the title, the Folder field, and Cancel and Add.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)
	d.Paste("~/Music")

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	plain := designtest.CaretPlain(cv)
	assert.Contains(t, plain, "╭─ Add folder ─")
	assert.Contains(t, plain, labelCopy)
	assert.Contains(t, plain, "~/Music▏")
	assert.Contains(t, plain, "Cancel    Add")
	assert.Equal(t, form.Gaps(1), d.Gaps())
	assert.Equal(t, 1, strings.Count(plain, "╭─"))
}

// TestDialogClick covers clicks out of the focus order, which do nothing. It also covers Cancel
// closing the dialog and the field taking the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := folderRig(t)

	_, closed := d.Click(-1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, addCopy) + 1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)

	_, closed = d.Click(designtest.Control(t, d, labelCopy))
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, labelCopy), d.Focus.At)
}

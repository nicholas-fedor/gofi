// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestNew covers the name dialogs as they open, both with the focus on the field:
//   - New playlist, with its field empty and Create its button.
//   - Rename playlist, with the playlist's name in its field and Save its button.
func TestNew(t *testing.T) {
	t.Parallel()

	created := newCreate(nameDeps{Save: nil, Done: nil, Run: nil})
	assert.Equal(t, newTitle, created.Title)
	assert.Equal(t, createCopy, created.Action)
	assert.Empty(t, created.Input.Text())
	assert.Equal(t, designtest.Control(t, created, form.NameCopy), created.Focus.At)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, created.Status)

	renamed := newRename(nameDeps{Save: nil, Done: nil, Run: nil}, "Late Night")
	assert.Equal(t, renameTitle, renamed.Title)
	assert.Equal(t, box.SaveCopy, renamed.Action)
	assert.Equal(t, status.SavingCopy, renamed.busy)
	assert.Equal(t, "Late Night", renamed.Input.Text())

	renamed.Release()
	renamed.OverPanel()
}

// TestDialogLand covers a name the playlists refuse. The status line says "That name is taken", and
// the dialog does not close. It also covers the outcome of a save the dialog no longer waits for or
// of another dialog, which the dialog drops.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d, _ := testDialog(t, playlists.ErrExists)
	d.Paste("Late Night")

	cmd, _ := d.Key(keymap.Enter, "")
	msg := cmd()

	_, closed, ok := d.Land(msg)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, status.NameTakenCopy, d.Status.Text)

	_, _, ok = d.Land(msg)
	assert.True(t, ok, "an old save is still the dialog's")

	other, _ := testDialog(t, nil)
	_, _, ok = other.Land(msg)
	assert.False(t, ok, "another dialog's save is not this one's")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// testDialog returns a New playlist dialog whose save answers with err and records the name it
// saved, and whose done records the name that went through.
//
// Parameters:
//   - t: the test.
//   - err: the save's failure, or nil.
//
// Returns:
//   - *nameDialog: the dialog.
//   - *[]string: the names saved, in order.
func testDialog(t *testing.T, err error) (*nameDialog, *[]string) {
	t.Helper()

	var saved []string

	return newCreate(nameDeps{
		Save: func(_ context.Context, name string) error {
			saved = append(saved, name)

			return err
		},
		Done: func(name string) tea.Cmd {
			saved = append(saved, "done "+name)

			return nil
		},
		Run: designtest.Run(t),
	}), &saved
}

// TestDialogKey covers the name dialog's keys:
//   - typing and pasting go into the name.
//   - tab and the arrows move the focus.
//   - enter saves the name, which closes the dialog.
//   - esc closes the dialog.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d, saved := testDialog(t, nil)

	for _, char := range "Trip" {
		_, closed := d.Key(string(char), string(char))
		assert.False(t, closed)
	}

	assert.Nil(t, d.Paste(" Hop"))
	assert.Equal(t, "Trip Hop", d.Input.Text())

	_, closed := d.Key(keymap.NextFocus, "")
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, box.CancelCopy), d.Focus.At)

	_, closed = d.Key(keymap.NextFocus, "")
	assert.False(t, closed)

	assert.Nil(t, d.Paste("ignored"), "a paste with the field out of focus types nothing")
	assert.Equal(t, "Trip Hop", d.Input.Text())

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, creatingCopy, d.Status.Text)

	cmd, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Nil(t, cmd)
	assert.Equal(t, []string{"Trip Hop", "done Trip Hop"}, *saved)

	d.Key("x", "x")
	assert.Equal(t, "Trip Hop", d.Input.Text(), "keys on a button type nothing")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
}

// TestDialogDraw covers the dialog drawn in the middle of its area. It shows its title and the Name
// field with its text. Cancel and the save are at its bottom right, and its blank rows are a
// one-field form's.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d, _ := testDialog(t, nil)
	d.Paste("Trip Hop")

	cv := canvas.New(96, 29, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}, pal)

	frame := cv.Plain()
	assert.Contains(t, frame, "╭─ New playlist ─")
	assert.Contains(t, frame, "Name")
	assert.Contains(t, frame, "Trip Hop")
	assert.Contains(t, frame, "Cancel    Create")
	assert.Equal(t, form.Gaps(1), d.Gaps())
}

// TestDialogClick covers clicks on the controls:
//   - Cancel closes the dialog.
//   - a place past the controls clicks nothing.
//   - the save saves.
//   - the field takes the focus.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d, _ := testDialog(t, nil)
	d.Paste("Trip Hop")

	_, closed := d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)

	_, closed = d.Click(designtest.Control(t, d, createCopy) + 1)
	assert.False(t, closed)

	cmd, closed := d.Click(designtest.Control(t, d, createCopy))
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, form.NameCopy))
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, form.NameCopy), d.Focus.At)
}

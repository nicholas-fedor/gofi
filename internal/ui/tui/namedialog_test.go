// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// testNameDialog returns a New playlist dialog whose save answers with err and records the name it
// saved, and whose done records the name that went through.
func testNameDialog(t *testing.T, err error) (*nameDialog, *[]string) {
	t.Helper()

	var saved []string

	return &nameDialog{
		save: func(_ context.Context, name string) error {
			saved = append(saved, name)

			return err
		},
		done: func(name string) tea.Cmd {
			saved = append(saved, "done "+name)

			return nil
		},
		run:    testRun(t),
		status: flowStatus{text: "", tone: toneNone}, title: newPlaylistTitle, action: createCopy, busy: creatingCopy,
		name: newTextField(""), focus: focusRing{at: nameFieldControl, count: nameControls}, gen: 0,
	}, &saved
}

// TestNameDialogKeys covers the name dialog's keys and clicks: typing and pasting into the name,
// tab and the arrows moving the focus, enter and a click on the save saving the name, which
// closes the dialog, Cancel and esc closing it, and a click on no control doing nothing.
func TestNameDialogKeys(t *testing.T) {
	t.Parallel()

	dialog, saved := testNameDialog(t, nil)

	for _, char := range "Trip" {
		_, closed := dialog.key(string(char), string(char))
		assert.False(t, closed)
	}

	assert.Nil(t, dialog.paste(" Hop"))
	assert.Equal(t, "Trip Hop", dialog.name.text())

	_, closed := dialog.key(keymap.NextFocus, "")
	assert.False(t, closed)
	assert.Equal(t, nameCancelControl, dialog.focus.at)

	_, closed = dialog.key(keymap.NextFocus, "")
	assert.False(t, closed)

	assert.Nil(t, dialog.paste("ignored"), "a paste with the field out of focus types nothing")
	assert.Equal(t, "Trip Hop", dialog.name.text())

	cmd, closed := dialog.key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, creatingCopy, dialog.status.text)

	cmd, closed, ok := dialog.land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Nil(t, cmd)
	assert.Equal(t, []string{"Trip Hop", "done Trip Hop"}, *saved)

	_, closed = dialog.click(nameCancelControl)
	assert.True(t, closed)

	_, closed = dialog.click(nameControls)
	assert.False(t, closed)

	cmd, closed = dialog.click(nameSaveControl)
	assert.NotNil(t, cmd)
	assert.False(t, closed)

	_, closed = dialog.key(keymap.Esc, "")
	assert.True(t, closed)

	dialog.release()
	dialog.overPanel()
	panelConfirm{settingsConfirm: nil}.overPanel()
	assert.Equal(t, formGaps(1), dialog.gaps())
}

// TestNameDialogRefused covers a name the playlists refuse, which the status line names and the
// dialog stays open over, and the outcome of a save the dialog no longer waits for, or of another
// dialog, which it drops.
func TestNameDialogRefused(t *testing.T) {
	t.Parallel()

	dialog, _ := testNameDialog(t, playlists.ErrExists)
	dialog.name = newTextField("Late Night")

	cmd, _ := dialog.press()
	msg := cmd()

	_, closed, ok := dialog.land(msg)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, nameTakenCopy, dialog.status.text)

	_, _, ok = dialog.land(msg)
	assert.True(t, ok, "an old save is still the dialog's")

	other, _ := testNameDialog(t, nil)
	_, _, ok = other.land(msg)
	assert.False(t, ok, "another dialog's save is not this one's")

	_, _, ok = dialog.land(stateMsg{})
	assert.False(t, ok)
}

// TestNameDialogDraw covers the dialog drawn in the middle of its area, as the New playlist board
// draws it: its title, the Name field with its text, and Cancel and the save at its bottom right.
func TestNameDialogDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	dialog, _ := testNameDialog(t, nil)
	dialog.name = newTextField("Trip Hop")

	cv := canvas.New(96, 29, pal.Base)
	dialog.draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}, pal)

	frame := cv.Plain()
	assert.Contains(t, frame, "╭─ New playlist ─")
	assert.Contains(t, frame, "Name")
	assert.Contains(t, frame, "Trip Hop")
	assert.Contains(t, frame, "Cancel    Create")
}

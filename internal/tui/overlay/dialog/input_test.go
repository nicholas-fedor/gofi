// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// scrollingDialog is a dialog with a list the wheel moves through, which records each step.
type scrollingDialog struct {
	fakeDialog

	// steps are the steps of the wheel the dialog took, in order.
	steps []string
}

// Scroll records the step.
//
// Parameters:
//   - key: the key's name.
//
// Returns:
//   - tea.Cmd: always nil.
func (d *scrollingDialog) Scroll(key string) tea.Cmd {
	d.steps = append(d.steps, key)

	return nil
}

// hoveringDialog is a dialog with a menu that follows the pointer, which records each hover.
type hoveringDialog struct {
	fakeDialog

	// hovers are the places in the focus order the pointer moved over, in order.
	hovers []int
	// open reports whether the dialog's menu shows.
	open bool
}

// Hover records the place.
//
// Parameters:
//   - at: the control's place in the focus order.
func (d *hoveringDialog) Hover(at int) {
	d.hovers = append(d.hovers, at)
}

// MenuOpen reports whether the dialog's menu shows.
//
// Returns:
//   - bool: whether it shows.
func (d *hoveringDialog) MenuOpen() bool {
	return d.open
}

// typingDialog is a dialog whose field has the focus, which places the caret at the left of the
// box's first row inside its border.
type typingDialog struct {
	fakeDialog
}

// Draw draws the box with the caret in it.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the box in.
//   - pal: the palette.
func (d *typingDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	d.fakeDialog.Draw(cv, area, pal)

	rect, _ := box.Drawn(cv)
	cv.PlaceCaret(rect.Col+2, rect.Row+1)
}

// emptyHost returns a host without specs or an open dialog.
//
// Returns:
//   - *Host: the host.
func emptyHost() *Host {
	return NewHost(&HostDeps{Runtime: nil, Toasts: nil, Specs: nil, CloseSettings: nil, Repaint: nil})
}

// TestDialogClickWithoutDialog covers the clicks on a dialog's zones while no dialog shows.
//
// The host takes a click on a control and does nothing with it. It leaves a click on the box alone
// because the box is no control.
func TestDialogClickWithoutDialog(t *testing.T) {
	t.Parallel()

	h := emptyHost()

	cmd, ours := h.dialogClick(ControlZone{Index: 0})
	assert.Nil(t, cmd, "with no dialog open a click does nothing")
	assert.True(t, ours)

	_, ours = h.dialogClick(box.Zone{})
	assert.False(t, ours, "the box is no control")
}

// TestBeneathClickWithoutFirstRun covers a click on the first run's controls while it does not
// show, which the host takes and does nothing with.
func TestBeneathClickWithoutFirstRun(t *testing.T) {
	t.Parallel()

	h := emptyHost()

	cmd, ok := h.beneathClick(BeneathZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd, "with no first run a click does nothing")
}

// TestFlowHolds covers the dialogs holding the mouse only in the layouts that draw them, and the
// zones on which a click goes to the dialog on top.
func TestFlowHolds(t *testing.T) {
	t.Parallel()

	h := emptyHost()
	assert.False(t, h.Holds(120, 36))

	h.beneath = &fakeDialog{}
	assert.True(t, h.Holds(120, 36))
	assert.False(t, h.Holds(37, 12), "the mini layout draws no dialog")
	assert.True(t, h.Takes(BeneathZone{Index: 0}))
	assert.False(t, h.Takes(ControlZone{Index: 0}))
	assert.True(t, h.Takes(box.Zone{}))
	assert.False(t, h.Takes(nil))

	h.dialog = &fakeDialog{}
	assert.False(t, h.Takes(BeneathZone{Index: 0}))
	assert.True(t, h.Takes(ControlZone{Index: 0}))
}

// TestHostCaret covers the caret of the dialogs. The dialog beneath the others has it while it
// shows alone. The dialog open over it takes it, with or without a field of its own.
func TestHostCaret(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := style.New(themes[0])
	drawn := func(h *Host) bool {
		cv := canvas.New(120, 36, pal.Base)
		h.Draw(cv, &pal)

		_, ok := cv.Caret()

		return ok
	}

	h := emptyHost()
	h.beneath = &typingDialog{fakeDialog{over: nil, gaps: nil, width: 40, height: 10}}
	assert.True(t, drawn(h), "the dialog beneath has the caret while it shows alone")

	h.dialog = &fakeDialog{over: nil, gaps: nil, width: 20, height: 5}
	assert.False(t, drawn(h), "a dialog over it without a field takes the keys and the caret")

	h.dialog = &typingDialog{fakeDialog{over: nil, gaps: nil, width: 20, height: 5}}
	assert.True(t, drawn(h), "a dialog over it with a field has the caret")
}

// TestHostScroll covers the wheel over the dialogs.
//
// The dialog open over the screen takes each step when it has a list. The host passes on no step
// for a dialog without a list, without a dialog, or in a window too small to show the dialog.
func TestHostScroll(t *testing.T) {
	t.Parallel()

	h := emptyHost()
	assert.Nil(t, h.Scroll(keymap.Down, 120, 36), "no dialog")

	h.dialog = &fakeDialog{}
	assert.Nil(t, h.Scroll(keymap.Down, 120, 36), "a dialog without a list")

	scrolling := &scrollingDialog{fakeDialog: fakeDialog{}, steps: nil}
	h.dialog = scrolling
	h.Scroll(keymap.Down, 120, 36)
	h.Scroll(keymap.Up, 120, 36)
	h.Scroll(keymap.Down, 30, 5)
	assert.Equal(t, []string{keymap.Down, keymap.Up}, scrolling.steps)
}

// TestHostHover covers the pointer over the dialogs:
//   - a dialog with a menu that follows the pointer takes the place of each of its controls under
//     the pointer, and no other zone.
//   - its open menu counts only in a window that shows the dialog.
//   - a dialog without such a menu and no dialog take no hover and show no menu.
func TestHostHover(t *testing.T) {
	t.Parallel()

	h := emptyHost()
	h.Hover(ControlZone{Index: 3})
	assert.False(t, h.MenuOpen(120, 36), "no dialog")

	h.dialog = &fakeDialog{}
	h.Hover(ControlZone{Index: 3})
	assert.False(t, h.MenuOpen(120, 36), "a dialog without a menu that follows the pointer")

	hovering := &hoveringDialog{fakeDialog: fakeDialog{}, hovers: nil, open: false}
	h.dialog = hovering
	assert.False(t, h.MenuOpen(120, 36), "its menu is closed")

	hovering.open = true
	assert.True(t, h.MenuOpen(120, 36))
	assert.False(t, h.MenuOpen(30, 5), "a window too small to show the dialog")

	h.Hover(ControlZone{Index: 3})
	h.Hover(box.Zone{})
	h.Hover(BeneathZone{Index: 4})
	h.Hover(nil)
	h.Hover(ControlZone{Index: 12})
	assert.Equal(t, []int{3, 12}, hovering.hovers)
}

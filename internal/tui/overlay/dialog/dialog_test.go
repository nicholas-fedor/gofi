// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"os"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fakeDialog is a dialog of a fixed size whose blank rows the tests choose, drawn with DrawBox.
type fakeDialog struct {
	// over records the box DrawOver drew over, or nil while it has not drawn.
	over *layout.Rect
	// gaps are the rows the dialog names as blank.
	gaps []int
	// width and height are the dialog's size, borders included.
	width, height int
}

// The fake is a Dialog. The tests call the methods the TUI calls on an open dialog.
var _ Dialog = (*fakeDialog)(nil)

// Draw draws the box, with each row's number at its left inside the border.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the box in.
//   - pal: the palette.
func (d *fakeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, "Fake", d.width, d.height, pal)

	for row := 1; row < rect.Height-1; row++ {
		if !slices.Contains(d.gaps, row) {
			cv.Text(rect.Col+1, rect.Row+row, string(rune('0'+row%10)), pal.Style(theme.Text, theme.Surface, false), 1)
		}
	}
}

// Key closes the dialog on any key.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always true.
func (d *fakeDialog) Key(string, string) (tea.Cmd, bool) { return nil, true }

// Land takes in no outcome.
//
// Returns:
//   - cmd: always nil.
//   - closed: always false.
//   - ok: always false.
func (d *fakeDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) { return nil, false, false }

// Click does nothing.
//
// Returns:
//   - tea.Cmd: always nil.
//   - bool: always false.
func (d *fakeDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste ignores pasted text.
//
// Returns:
//   - tea.Cmd: always nil.
func (d *fakeDialog) Paste(string) tea.Cmd { return nil }

// Release drops nothing.
func (d *fakeDialog) Release() {}

// fullDialog is a fakeDialog that shows only in the full layout.
type fullDialog struct {
	fakeDialog
}

// FullOnly names the dialog.
//
// Returns:
//   - string: the name.
func (fullDialog) FullOnly() string { return "Wide dialog" }

// panelDialog is a fakeDialog that shows over the main panel.
type panelDialog struct {
	fakeDialog
}

// OverPanel marks the dialog.
func (panelDialog) OverPanel() {}

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestShows covers the layouts each dialog shows in:
//   - a dialog shows in the compact and full layouts.
//   - a full only dialog shows in the full layout alone.
//   - a dialog that shows over the main panel does so in the full layout alone.
func TestShows(t *testing.T) {
	t.Parallel()

	plain, full, panel := &fakeDialog{}, &fullDialog{}, &panelDialog{}

	assert.True(t, shows(plain, layout.Compact))
	assert.True(t, shows(plain, layout.Full))
	assert.False(t, shows(plain, layout.Mini))
	assert.False(t, shows(full, layout.Compact))
	assert.True(t, shows(full, layout.Full))

	assert.True(t, showsOverPanel(panel, layout.Full))
	assert.False(t, showsOverPanel(panel, layout.Compact))
	assert.False(t, showsOverPanel(plain, layout.Full))
}

// fakeOutcome is the outcome of a call of the dialog that owner names.
type fakeOutcome struct {
	// owner is the dialog that asked.
	owner any
	// gen is the call's number.
	gen uint64
}

// The fake is an outcome.
var _ Outcome = fakeOutcome{owner: nil, gen: 0}

// Call returns the dialog that asked and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the number.
func (o fakeOutcome) Call() (any, uint64) {
	return o.owner, o.gen
}

// TestClaim covers how a dialog takes messages:
//   - it takes the outcome of its own current call.
//   - it drops its own outcome of an earlier call.
//   - it leaves alone another dialog's outcome, an outcome of no dialog, and a message that is no
//     outcome.
func TestClaim(t *testing.T) {
	t.Parallel()

	first, second := &fakeDialog{over: nil, gaps: nil, width: 1, height: 1}, &fakeDialog{
		over: nil, gaps: nil, width: 2, height: 2,
	}

	// tests lists each message, the dialog it is offered to, and how the dialog takes it.
	tests := []struct {
		// msg is the message.
		msg tea.Msg
		// owner is the dialog offered it.
		owner any
		// name names the case.
		name string
		// current reports whether the message is the dialog's current outcome.
		current bool
		// mine reports whether the message is one of the dialog's outcomes.
		mine bool
	}{
		{name: "current", msg: fakeOutcome{owner: first, gen: 2}, owner: first, current: true, mine: true},
		{name: "earlier call", msg: fakeOutcome{owner: first, gen: 1}, owner: first, current: false, mine: true},
		{name: "other dialog", msg: fakeOutcome{owner: second, gen: 2}, owner: first, current: false, mine: false},
		{name: "no dialog", msg: fakeOutcome{owner: nil, gen: 2}, owner: nil, current: false, mine: false},
		{name: "no outcome", msg: tea.KeyPressMsg{}, owner: first, current: false, mine: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			current, mine := Claim(tt.owner, 2, tt.msg)
			assert.Equal(t, tt.current, current)
			assert.Equal(t, tt.mine, mine)
		})
	}
}

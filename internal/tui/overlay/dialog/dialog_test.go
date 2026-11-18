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

// The fake is a Dialog, so the tests exercise what the TUI drives an open dialog through.
var _ Dialog = (*fakeDialog)(nil)

// Draw draws the box, with each row's number at its left inside the border.
func (d *fakeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, "Fake", d.width, d.height, pal)

	for row := 1; row < rect.Height-1; row++ {
		if !slices.Contains(d.gaps, row) {
			cv.Text(rect.Col+1, rect.Row+row, string(rune('0'+row%10)), pal.Style(theme.Text, theme.Surface, false), 1)
		}
	}
}

// Key closes the dialog on any key.
func (d *fakeDialog) Key(string, string) (tea.Cmd, bool) { return nil, true }

// Land takes in no outcome.
func (d *fakeDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) { return nil, false, false }

// Click does nothing.
func (d *fakeDialog) Click(int) (tea.Cmd, bool) { return nil, false }

// Paste ignores pasted text.
func (d *fakeDialog) Paste(string) tea.Cmd { return nil }

// Release drops nothing.
func (d *fakeDialog) Release() {}

// fullDialog is a fakeDialog that shows only in the full layout.
type fullDialog struct {
	fakeDialog
}

// FullOnly names the dialog.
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

	assert.True(t, Shows(plain, layout.Compact))
	assert.True(t, Shows(plain, layout.Full))
	assert.False(t, Shows(plain, layout.Mini))
	assert.False(t, Shows(full, layout.Compact))
	assert.True(t, Shows(full, layout.Full))

	assert.True(t, ShowsOverPanel(panel, layout.Full))
	assert.False(t, ShowsOverPanel(panel, layout.Compact))
	assert.False(t, ShowsOverPanel(plain, layout.Full))
}

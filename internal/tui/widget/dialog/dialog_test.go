// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	box := DrawBox(cv, area, "Fake", d.width, d.height, pal)

	for row := 1; row < box.Height-1; row++ {
		if !slices.Contains(d.gaps, row) {
			cv.Text(box.Col+1, box.Row+row, string(rune('0'+row%10)), pal.Style(theme.Text, theme.Surface, false), 1)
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

// gappedDialog is a fakeDialog that names its gaps and draws over itself.
type gappedDialog struct {
	fakeDialog
}

// Gaps returns the gaps the test chose.
func (d *gappedDialog) Gaps() []int { return d.gaps }

// DrawOver records the box it draws over.
func (d *gappedDialog) DrawOver(_ *canvas.Canvas, _, box *layout.Rect, _ *style.Palette) {
	shown := *box
	d.over = &shown
}

// gofiPalette returns the palette of the default built-in theme.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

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

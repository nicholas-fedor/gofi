// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"slices"
	"testing"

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

// The fake is a Drawer, so the tests exercise what fitting draws.
var _ Drawer = (*fakeDialog)(nil)

// Draw draws the box, with each row's number at its left inside the border.
func (d *fakeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := DrawBox(cv, area, "Fake", d.width, d.height, pal)

	for row := 1; row < rect.Height-1; row++ {
		if !slices.Contains(d.gaps, row) {
			cv.Text(rect.Col+1, rect.Row+row, string(rune('0'+row%10)), pal.Style(theme.Text, theme.Surface, false), 1)
		}
	}
}

// gappedDialog is a fakeDialog that names its gaps and draws over itself.
type gappedDialog struct {
	fakeDialog
}

// Gaps returns the gaps the test chose.
func (d *gappedDialog) Gaps() []int { return d.gaps }

// DrawOver records the box it draws over.
func (d *gappedDialog) DrawOver(_ *canvas.Canvas, _, rect *layout.Rect, _ *style.Palette) {
	shown := *rect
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

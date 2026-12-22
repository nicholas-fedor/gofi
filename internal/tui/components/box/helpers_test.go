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

// The fake is a Drawer, which is what DrawFitted takes.
var _ Drawer = (*fakeDialog)(nil)

// Draw draws the box, with each row's number at its left inside the border.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the box in.
//   - pal: the palette.
func (d *fakeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := DrawBox(cv, area, "Fake", d.width, d.height, pal)

	for row := 1; row < rect.Height-1; row++ {
		if !slices.Contains(d.gaps, row) {
			cv.Text(rect.Col+1, rect.Row+row, string(rune('0'+row%10)), pal.Style(theme.Text, theme.Surface, false), 1)
		}
	}
}

// gappedDialog is a fakeDialog that lists its gaps and draws over itself.
type gappedDialog struct {
	fakeDialog
}

// Gaps returns the gaps the test chose.
//
// Returns:
//   - []int: the rows.
func (d *gappedDialog) Gaps() []int { return d.gaps }

// DrawOver records the box it draws over.
//
// Parameters:
//   - rect: the box.
func (d *gappedDialog) DrawOver(_ *canvas.Canvas, _, rect *layout.Rect, _ *style.Palette) {
	shown := *rect
	d.over = &shown
}

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

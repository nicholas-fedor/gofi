// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// The plain http warning of the Add dialogs.
const (
	// PlainWarningCopy warns that a server address sends credentials unencrypted. No board
	// shows it.
	PlainWarningCopy = style.GlyphFailed + " Not encrypted" + style.Separator + "use https"
	// plainWarningRow is the warning's row in a dialog whose first field is the Server URL: the
	// row under the field's fill, which holds the field's line while it has focus.
	plainWarningRow = Top + 2
	// UnchangedCopy fills an empty password that keeps the stored credentials.
	UnchangedCopy = "unchanged"
)

// DrawPlainWarning draws the warning under a form's first field, its address, when the address
// is plain http outside a private network, as DrawPlainWarningAt draws it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - url: the address field.
//   - pal: the styles to draw with.
func DrawPlainWarning(cv *canvas.Canvas, box *layout.Rect, url *Input, pal *style.Palette) {
	DrawPlainWarningAt(cv, box, url, 0, pal)
}

// DrawPlainWarningAt draws a dim warning on the row under a form's address field, where its line
// shows while it has focus, when the address is plain http outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - url: the address field.
//   - index: the field's place among the form's fields, from the top.
//   - pal: the styles to draw with.
func DrawPlainWarningAt(cv *canvas.Canvas, box *layout.Rect, url *Input, index int, pal *style.Palette) {
	if !httpx.PlainPublic(url.Text()) {
		return
	}

	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	dim := pal.Style(theme.TextDim, theme.Surface, false)

	cv.Text(col, box.Row+plainWarningRow+index*Stride, canvas.Fit(PlainWarningCopy, width), dim, width)
}

// DrawUnchanged writes unchanged in text-dim in an empty password field away from the focus,
// whose stored credentials an edit keeps.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - index: the field's place among the form's fields, from the top.
//   - pal: the styles to draw with.
func DrawUnchanged(cv *canvas.Canvas, box *layout.Rect, index int, pal *style.Palette) {
	col, width := box.Col+dialog.Inset+TextInset, box.Width-dialog.Insets-TextInset

	cv.Text(col, box.Row+Top+index*Stride+1, canvas.Fit(UnchangedCopy, width),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), width)
}

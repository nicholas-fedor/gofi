// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// The plain http warning of the Add dialogs.
const (
	// plainWarningCopy warns that a server address sends credentials unencrypted. No board
	// shows it.
	plainWarningCopy = style.GlyphFailed + " Not encrypted" + style.Separator + "use https"
	// plainWarningRow is the warning's row in a dialog whose first field is the Server URL: the
	// row under the field's fill, which holds the field's line while it has focus.
	plainWarningRow = formTop + 2
)

// drawPlainWarning draws the warning under a form's first field, its address, when the address
// is plain http outside a private network, as drawPlainWarningAt draws it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - url: the address field.
//   - pal: the styles to draw with.
func drawPlainWarning(cv *canvas.Canvas, box *layout.Rect, url *textField, pal *style.Palette) {
	drawPlainWarningAt(cv, box, url, 0, pal)
}

// drawPlainWarningAt draws a dim warning on the row under a form's address field, where its line
// shows while it has focus, when the address is plain http outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - url: the address field.
//   - index: the field's place among the form's fields, from the top.
//   - pal: the styles to draw with.
func drawPlainWarningAt(cv *canvas.Canvas, box *layout.Rect, url *textField, index int, pal *style.Palette) {
	if !httpx.PlainPublic(url.text()) {
		return
	}

	col, width := box.Col+dialogInset, box.Width-dialogInsets
	dim := pal.Style(theme.TextDim, theme.Surface, false)

	cv.Text(col, box.Row+plainWarningRow+index*fieldStride, canvas.Fit(plainWarningCopy, width), dim, width)
}

// drawUnchanged writes unchanged in text-dim in an empty password field away from the focus,
// whose stored credentials an edit keeps.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - index: the field's place among the form's fields, from the top.
//   - pal: the styles to draw with.
func drawUnchanged(cv *canvas.Canvas, box *layout.Rect, index int, pal *style.Palette) {
	col, width := box.Col+dialogInset+fieldTextInset, box.Width-dialogInsets-fieldTextInset

	cv.Text(col, box.Row+formTop+index*fieldStride+1, canvas.Fit(unchangedCopy, width),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), width)
}

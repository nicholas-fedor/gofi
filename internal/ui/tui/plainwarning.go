// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// The plain http warning of the Add dialogs.
const (
	// plainWarningCopy warns that a server address sends credentials unencrypted. No board
	// shows it.
	plainWarningCopy = glyphFailed + " Not encrypted" + separator + "use https"
	// plainWarningRow is the warning's row in a dialog whose first field is the Server URL: the
	// row under the field's fill, which holds the field's line while it has focus.
	plainWarningRow = formTop + 2
)

// drawPlainWarning draws [plainWarningCopy] in the dim text on the row under a dialog's Server
// URL field, the dialog's first field, when the address is plain http to a host that may be
// public. The row holds the field's line while it has focus, so callers draw the warning only
// while the field has none. LAN servers often have no TLS, so plain http to a private address
// or a local name draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box, including its border.
//   - url: the Server URL field.
//   - pal: the styles to draw with.
func drawPlainWarning(cv *canvas.Canvas, box *rect, url *textField, pal *palette) {
	if !httpx.PlainPublic(url.text()) {
		return
	}

	col, width := box.col+dialogInset, box.width-dialogInsets
	dim := pal.style(theme.TextDim, theme.Surface, false)

	cv.Text(col, box.row+plainWarningRow, canvas.Fit(plainWarningCopy, width), dim, width)
}

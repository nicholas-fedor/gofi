// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// The plain http warning of the Add dialogs.
const (
	// PlainWarningCopy warns that a server address sends credentials unencrypted. No board
	// shows it.
	PlainWarningCopy = style.GlyphFailed + " Not encrypted" + style.Separator + "use https"
	// plainWarningRow is how far the warning's row sits below its field's label. It is the row
	// under the field's fill, which holds the field's line while it has focus.
	plainWarningRow = 2
	// UnchangedCopy fills an empty password that keeps the stored credentials.
	UnchangedCopy = "unchanged"
)

// DrawPlainWarning draws a dim warning on the row under a form's address field, where its line
// shows while it has focus. The caller draws it for an address that sends credentials
// unencrypted, such as plain http outside a private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the address field's place, as [Places] gives it.
//   - pal: the styles to draw with.
func DrawPlainWarning(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	dim := pal.Style(theme.TextDim, theme.Surface, false)

	cv.Text(place.Col, place.Row+plainWarningRow, canvas.Fit(PlainWarningCopy, place.Width), dim, place.Width)
}

// DrawUnchanged writes unchanged in text-dim in an empty password field away from the focus,
// whose stored credentials an edit keeps.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the field's place, as [Places] gives it.
//   - pal: the styles to draw with.
func DrawUnchanged(cv *canvas.Canvas, place *layout.Rect, pal *style.Palette) {
	col, width := place.Col+TextInset, place.Width-TextInset

	cv.Text(col, place.Row+1, canvas.Fit(UnchangedCopy, width), pal.Style(theme.TextDim, theme.SurfaceAlt, false),
		width)
}

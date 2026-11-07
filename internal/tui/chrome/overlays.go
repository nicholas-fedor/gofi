// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// HelpCloseZone covers the window while the help overlay shows, so any click closes it.
type HelpCloseZone struct{}

// ToastZone is a toast, which a click dismisses.
type ToastZone struct {
	// Index is the toast's place in the stack, oldest first.
	Index int
}

// ToastTag returns the zone of a toast, for the stack to mark its toasts with.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - any: the toast's [ToastZone].
func ToastTag(index int) any {
	return ToastZone{Index: index}
}

// drawTooSmall draws the message shown below the minimum window size: gofi's name, then Window
// too small and the size the window needs.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pal: the styles to draw with.
func drawTooSmall(cv *canvas.Canvas, pal *style.Palette) {
	// Rows of the message.
	const (
		nameRow = iota
		titleRow
		hintRow
	)

	cv.Text(1, nameRow, build.Name, pal.AccentBold, -1)
	cv.Text(1, titleRow, "Window too small", pal.Title, -1)
	cv.Text(1, hintRow, fmt.Sprintf("needs at least %d×%d", layout.MinWidth, layout.MinHeight), pal.Muted, -1)
}

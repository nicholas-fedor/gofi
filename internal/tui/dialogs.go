// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// dialogShows reports whether the open flow dialog shows in a window: in the compact and full
// layouts, or only in the full layout for a [dialog.FullOnly].
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a flow dialog is open and shows.
func (vw *view) dialogShows(width, height int) bool {
	if vw.dialog == nil {
		return false
	}

	return dialog.Shows(vw.dialog, layout.For(width, height))
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Rows returns how many entries the Up next panel shows: its rows inside the border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func Rows(height int) int {
	return layout.PanelHeight(height) - style.BorderCells
}

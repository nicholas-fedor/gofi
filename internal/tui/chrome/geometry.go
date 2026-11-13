// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// UpNextRows returns how many entries the Up next panel shows: its rows inside the border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func UpNextRows(height int) int {
	return layout.PanelHeight(height) - style.BorderCells
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package layout

// Rect is a rectangle of cells.
type Rect struct {
	// Col is the left column.
	Col int
	// Row is the top row.
	Row int
	// Width is the width in cells.
	Width int
	// Height is the height in cells.
	Height int
}

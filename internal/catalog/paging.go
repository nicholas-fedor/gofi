// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "cmp"

// Paging is how a source's listings load page by page. Its zero value pages by
// [DefaultPageSize] rows and loads only the rows around what shows.
type Paging struct {
	// Rows is how many rows a page holds, or 0 for [DefaultPageSize].
	Rows int
	// Local reports whether the source returns a page from this computer, at once. A frontend then
	// loads the rows a dragged scrollbar passes as it moves, rather than once its thumb rests.
	Local bool
}

// PageRows returns how many rows a page has, which is Rows, or [DefaultPageSize] when Rows is 0.
//
// Returns:
//   - int: the rows.
func (p Paging) PageRows() int {
	return cmp.Or(p.Rows, DefaultPageSize)
}

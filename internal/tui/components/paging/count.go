// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// CountText formats how many rows a listing holds, such as "1,046", or "500+" while more rows
// may follow the 500 loaded so far.
//
// Parameters:
//   - win: the listing.
//
// Returns:
//   - string: the count, or "" while nothing has loaded.
func CountText[T any](win *catalog.Window[T]) string {
	length, more := win.Length()

	switch {
	case !more:
		return format.Thousands(length)
	case length == 0:
		return ""
	default:
		return format.Thousands(length) + "+"
	}
}

// RangeText describes the visible rows as "1–13 of 1,046". Rows past the known ones are left
// out of the range.
//
// Parameters:
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - length: how many rows are known.
//   - count: the listing's count, as CountText formats it.
//
// Returns:
//   - string: the range, or "" when no rows are known.
func RangeText(first, visible, length int, count string) string {
	if length == 0 {
		return ""
	}

	last := min(first+visible, length)

	return fmt.Sprintf("%s–%s of %s", format.Thousands(first+1), format.Thousands(last), count)
}

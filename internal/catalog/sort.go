// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "slices"

// SupportedSort returns the order a source lists albums in when it is asked for chosen: chosen
// itself when the source offers it, and recently added otherwise, which every source supports.
//
// Parameters:
//   - offered: the orders the source offers.
//   - chosen: the chosen order.
//
// Returns:
//   - AlbumSort: the order to list in.
func SupportedSort(offered []AlbumSort, chosen AlbumSort) AlbumSort {
	if slices.Contains(offered, chosen) {
		return chosen
	}

	return SortAdded
}

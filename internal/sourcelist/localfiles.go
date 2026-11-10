// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import "github.com/nicholas-fedor/gofi/internal/source"

// ApplyLocalSearch puts the music folders in search or leaves them out of it in listed, as the
// search.local setting says. The servers keep their own place in search.
//
// Parameters:
//   - listed: the sources, which change in place.
//   - on: whether a search of every source asks the music folders.
func ApplyLocalSearch(listed []source.Connection, on bool) {
	for i := range listed {
		if listed[i].Key == source.LocalKey {
			listed[i].InSearch = on
		}
	}
}

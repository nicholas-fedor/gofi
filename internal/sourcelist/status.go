// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import "github.com/nicholas-fedor/gofi/internal/source"

// UnlistedStatus returns the status of a source the sidebar does not list, such as internet
// radio.
//
// Parameters:
//   - key: the source name.
//
// Returns:
//   - source.Status: [source.StatusConnected] for internet radio, whose station plays, so it is
//     reachable, and [source.StatusUnchecked] for any other source.
func UnlistedStatus(key string) source.Status {
	if key == source.RadioKey {
		return source.StatusConnected
	}

	return source.StatusUnchecked
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// unlistedStatus returns the status of a source the sidebar does not list, such as internet
// radio.
//
// Parameters:
//   - key: the source name.
//
// Returns:
//   - Status: [accounts.StatusConnected] for internet radio, whose station plays, so it is reachable,
//     and [accounts.StatusUnchecked] for any other source.
func unlistedStatus(key string) accounts.Status {
	if key == source.RadioKey {
		return accounts.StatusConnected
	}

	return accounts.StatusUnchecked
}

// sidebarName names a source as the sidebar lists it, without its host, or by its kind for a
// source the sidebar does not list, such as Podcast.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - key: the key of the source.
//
// Returns:
//   - string: the name.
func sidebarName(lineup []menuEntry, key string) string {
	for i := range lineup {
		if lineup[i].key == key {
			return lineup[i].name
		}
	}

	return accounts.SourceLabel(key)
}

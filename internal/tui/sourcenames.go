// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// unlistedStatus returns the status of a source the sidebar does not list, such as internet
// radio.
//
// Parameters:
//   - key: the source name.
//
// Returns:
//   - Status: [source.StatusConnected] for internet radio, whose station plays, so it is reachable,
//     and [source.StatusUnchecked] for any other source.
func unlistedStatus(key string) source.Status {
	if key == source.RadioKey {
		return source.StatusConnected
	}

	return source.StatusUnchecked
}

// sidebarName names a source as the sidebar lists it, without its host, or by its kind for a
// source the sidebar does not list, such as Podcast.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - kinds: declares the label of each kind of source.
//   - key: the key of the source.
//
// Returns:
//   - string: the name.
func sidebarName(lineup []panel.Choice, kinds accounts.Declarer, key string) string {
	for i := range lineup {
		if lineup[i].Key == key {
			return lineup[i].Name
		}
	}

	return accounts.SourceLabel(key, kinds)
}

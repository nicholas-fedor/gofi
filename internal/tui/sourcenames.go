// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
)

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
func sidebarName(lineup []sourcelist.Choice, kinds accounts.Declarer, key string) string {
	for i := range lineup {
		if lineup[i].Key == key {
			return lineup[i].Name
		}
	}

	return accounts.SourceLabel(key, kinds)
}

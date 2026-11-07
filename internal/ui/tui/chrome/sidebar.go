// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

// SourceZone is a source of the sidebar, which a click lists on the Playlists view or as the
// active source.
type SourceZone struct {
	// Index is the source's position in display order.
	Index int
}

// AddSourceZone asks to add a source: the sidebar's Add source row and the Sources view's
// button.
type AddSourceZone struct{}

// SettingsZone opens and closes the Settings view, from the sidebar's last row.
type SettingsZone struct{}

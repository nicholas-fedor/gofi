// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

// SearchBoxZone is the search box in the header, which opens the Search view.
type SearchBoxZone struct{}

// HelpZone is the help hint in the header, which opens the help overlay.
type HelpZone struct{}

// TabZone opens a view: a row of the sidebar, the SOURCES header, or a tab of the tab strip.
type TabZone struct {
	// Number is the view's number, the key that opens it.
	Number int
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// AddStationMsg asks for the Add station dialog.
type AddStationMsg struct{}

// EditStationMsg asks for the Edit station dialog of a station the user keeps.
type EditStationMsg struct {
	// Name is what the user calls the station.
	Name string
	// URL is the stream address.
	URL string
	// Genre is the station's genre, or "".
	Genre string
	// Country is the station's country code, or "".
	Country string
}

// ImportStationsMsg asks for the Import M3U/PLS dialog.
type ImportStationsMsg struct {
	// Known are the stations the user keeps, by name and stream address, which an import leaves
	// out.
	Known []stations.Entry
}

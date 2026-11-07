// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

// Availability says how much of a listed track its source lets gofi play.
type Availability int

// Availabilities. The zero value is [Available].
const (
	// Available is a track the source plays in full.
	Available Availability = iota
	// PreviewOnly is a track the source serves only as a short preview, which gofi does not play.
	PreviewOnly
	// Unavailable is a track whose metadata the source shows but which it does not stream.
	Unavailable
)

// String says what the TUI shows beside a track the source cannot play.
//
// Returns:
//   - string: "", "preview only" or "unavailable".
func (a Availability) String() string {
	switch a {
	case PreviewOnly:
		return "preview only"
	case Unavailable:
		return "unavailable"
	case Available:
		return ""
	default:
		return ""
	}
}

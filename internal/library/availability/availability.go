// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package availability

// Availability tells whether something gofi lists, such as a playlist entry or a favorite, can
// still play.
type Availability int

// The availabilities.
const (
	// Available is what can play.
	Available Availability = iota
	// SourceGone is what comes from a source gofi does not have anymore, such as a removed
	// server.
	SourceGone
	// Missing is what its source does not hold anymore, such as a moved file, a removed
	// podcast's episode or a removed station.
	Missing
)

// String names an availability as the CLI shows it.
//
// Returns:
//   - string: such as available or source removed.
func (a Availability) String() string {
	switch a {
	case Available:
		return "available"
	case SourceGone:
		return "source removed"
	case Missing:
		return "missing"
	default:
		return "unknown"
	}
}

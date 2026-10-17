// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

// Availability says how much of a listed track its source lets gofi play.
type Availability int

// AvailabilityChecker is a source whose listings keep the tracks it cannot play in full, such as
// SoundCloud's, which lists a track it serves only as a preview and one it blocks for the
// account, so the TUI can show them dimmed. [Source.Open] refuses such a track. A source that
// leaves those tracks out of its listings leaves the interface out.
//
//nolint:iface // AvailabilityChecker is a plug-in contract. Its implementers and consumers live in other packages.
type AvailabilityChecker interface {
	// Availability returns how much of a track the source lets gofi play, as its listings last
	// said.
	//
	// Parameters:
	//   - ref: the track's Ref.
	//
	// Returns:
	//   - Availability: [Available] for a track the source plays, or one it has not listed.
	Availability(ref string) Availability
}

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

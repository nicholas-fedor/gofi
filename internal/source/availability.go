// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import "github.com/nicholas-fedor/gofi/internal/catalog"

// AvailabilityChecker is a source whose listings keep the tracks it cannot play in full, so the
// TUI can show them dimmed. SoundCloud's listings, for example, keep a track it serves only as a
// preview and one it blocks for the account. [Source.Open] refuses such a track. A source that
// leaves those tracks out of its listings leaves the interface out.
type AvailabilityChecker interface {
	// Availability returns how much of a track the source lets gofi play, as its listings last
	// said.
	//
	// Parameters:
	//   - ref: the track's Ref.
	//
	// Returns:
	//   - catalog.Availability: [catalog.Available] for a track the source plays, or one it has not
	//     listed.
	Availability(ref string) catalog.Availability
}

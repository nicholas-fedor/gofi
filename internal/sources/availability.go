// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import "github.com/nicholas-fedor/gofi/internal/media"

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
	Availability(ref string) media.Availability
}

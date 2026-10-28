// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

// trackNoun counts tracks, as in 18 tracks.
const trackNoun = "track"

// Tracks counts tracks with their noun, such as 0 tracks, 1 track or 1,287 tracks.
//
// Parameters:
//   - count: the number of tracks.
//
// Returns:
//   - string: the count with its noun.
func Tracks(count int) string {
	return Plural(count, trackNoun)
}

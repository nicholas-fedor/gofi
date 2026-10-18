// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import "github.com/nicholas-fedor/gofi/internal/sources/accounts"

// Nouns a playlist's count takes.
const (
	// videoNoun counts a playlist's videos, as in 412 videos.
	videoNoun = "video"
	// trackNoun counts a playlist's tracks, as in 18 tracks.
	trackNoun = "track"
)

// PlaylistCount describes how many tracks or videos a playlist holds, such as 1 video or 412
// videos for a playlist of a source that plays videos, or 42 tracks for any other.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - count: the number of tracks or videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func PlaylistCount(key string, count int) string {
	if count <= 0 {
		return ""
	}

	if accounts.PlaysVideos(key) {
		return Plural(count, videoNoun)
	}

	return Tracks(count)
}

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

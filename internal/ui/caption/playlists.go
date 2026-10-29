// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// videoNoun counts a playlist's videos, as in 412 videos.
const videoNoun = "video"

// PlaylistCount describes how many tracks or videos a playlist holds. A playlist of a source
// that plays videos reads such as 1 video or 412 videos. Any other reads such as 42 tracks.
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
		return format.Plural(count, videoNoun)
	}

	return format.Tracks(count)
}

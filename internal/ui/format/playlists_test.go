// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPlaylistCount covers a playlist's count: videos for a YouTube source's playlist, tracks for
// any other, separated thousands, and nothing for an unknown count.
func TestPlaylistCount(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 video", PlaylistCount("youtube:4", 1))
	assert.Equal(t, "1,287 videos", PlaylistCount("youtube:4", 1287))
	assert.Equal(t, "1 track", PlaylistCount("navidrome:1", 1))
	assert.Equal(t, "42 tracks", PlaylistCount("gofi", 42))
	assert.Empty(t, PlaylistCount("youtube:4", 0))
}

// TestTracks covers a track count with its noun, an empty count included, which a playlist's
// delete dialog names.
func TestTracks(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0 tracks", Tracks(0))
	assert.Equal(t, "1 track", Tracks(1))
	assert.Equal(t, "1,287 tracks", Tracks(1287))
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPlaysVideos covers telling a source whose tracks are videos by its key: a YouTube key in
// any account, and no other source.
func TestPlaysVideos(t *testing.T) {
	t.Parallel()

	assert.True(t, PlaysVideos("youtube:4"))
	assert.True(t, PlaysVideos("youtube"))
	assert.False(t, PlaysVideos("local"))
	assert.False(t, PlaysVideos("navidrome:1"))
	assert.False(t, PlaysVideos("youtubefan:3"), "only the kind before the colon counts")
	assert.False(t, PlaysVideos(""))
}

// TestUserPosted covers telling a source whose users post its tracks by its key: YouTube's and
// SoundCloud's, and no library's.
func TestUserPosted(t *testing.T) {
	t.Parallel()

	assert.True(t, UserPosted("youtube:4"))
	assert.True(t, UserPosted("soundcloud:6"))
	assert.False(t, UserPosted("local"))
	assert.False(t, UserPosted("navidrome:1"))
	assert.False(t, PlaysVideos("soundcloud:6"), "SoundCloud's tracks are no videos")
}

// TestKindOf covers the kind a key starts with: the part before the colon, or the whole key.
func TestKindOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, KindYouTube, kindOf("youtube:4"))
	assert.Equal(t, "local", kindOf("local"))
	assert.Empty(t, kindOf(""))
}

// TestSourceLabel covers naming known, empty and unknown sources by their keys.
func TestSourceLabel(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]string{
		"local": "Local", "navidrome:3": "Navidrome", "radio": "Internet radio", "youtube:7": "YouTube",
		"soundcloud:6": "SoundCloud", "": "Unknown", "funkwhale": "Funkwhale", "plex:2": "Plex",
		"jellyfin:1": "Jellyfin", "subsonic:4": "Subsonic",
	} {
		assert.Equal(t, want, SourceLabel(key), key)
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestYouTubeName covers the display name of a YouTube source: YouTube for a source named after
// its kind in any case, and any other name as the user chose it.
func TestYouTubeName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"youtube": "YouTube", "YOUTUBE": "YouTube", "YouTube": "YouTube", "yt": "yt", "youtube-2": "youtube-2",
	} {
		assert.Equal(t, want, youtubeName(name), name)
	}
}

// TestVideoSource covers telling a source whose tracks are videos by its key: a YouTube key in
// any account, and no other source.
func TestVideoSource(t *testing.T) {
	t.Parallel()

	assert.True(t, videoSource("youtube:4"))
	assert.True(t, videoSource("youtube"))
	assert.False(t, videoSource("local"))
	assert.False(t, videoSource("navidrome:1"))
	assert.False(t, videoSource("youtubefan:3"), "only the kind before the colon counts")
	assert.False(t, videoSource(""))
}

// TestPostedSource covers telling a source whose users post its tracks by its key: YouTube's and
// SoundCloud's, and no library's.
func TestPostedSource(t *testing.T) {
	t.Parallel()

	assert.True(t, postedSource("youtube:4"))
	assert.True(t, postedSource("soundcloud:6"))
	assert.False(t, postedSource("local"))
	assert.False(t, postedSource("navidrome:1"))
	assert.False(t, videoSource("soundcloud:6"), "SoundCloud's tracks are no videos")
}

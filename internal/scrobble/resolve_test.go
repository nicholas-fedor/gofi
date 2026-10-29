// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestIsServer covers telling a music server's source key from the sources that hear of no
// plays. Those are the local files, radio, and a YouTube or SoundCloud source. A YouTube or
// SoundCloud key looks like a server's.
func TestIsServer(t *testing.T) {
	t.Parallel()

	assert.True(t, isServer("subsonic:3"))
	assert.True(t, isServer("plex:4"))
	assert.False(t, isServer("youtube:7"))
	assert.False(t, isServer("soundcloud:8"))
	assert.False(t, isServer("local"))
	assert.False(t, isServer("radio"))
}

// TestTargetsYouTube covers where a YouTube video's play goes. It goes to ListenBrainz and
// Last.fm, as any track with an artist and a title does. It goes to no server, so no play waits
// for one.
func TestTargetsYouTube(t *testing.T) {
	t.Parallel()

	video := Track{
		Source: "youtube:7", Ref: "nTR4o5Qy9dk", Artist: "The Coastals", Title: "Night Drive", Album: "",
		Length: 0, Radio: false,
	}

	assert.Equal(t, []string{ListenBrainz, Lastfm}, targets(&video))
}

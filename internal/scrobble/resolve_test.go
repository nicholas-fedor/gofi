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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2eenv

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReadEnvironment covers reading every address from its variable, and none when the variables
// are empty. Loopback media and the null output are always on.
func TestReadEnvironment(t *testing.T) {
	for _, name := range variables() {
		t.Setenv(name, "")
	}

	assert.Equal(t, Overrides{LoopbackMedia: true, NullAudio: true}, Read(), "the switches are on in every e2e build")

	t.Setenv(ListenBrainzEnv, "http://127.0.0.1:1")
	t.Setenv(LastfmEnv, "http://127.0.0.1:2")
	t.Setenv(PlexTVEnv, "http://127.0.0.1:3")
	t.Setenv(RadioBrowserEnv, "http://127.0.0.1:4")
	t.Setenv(GoogleEnv, "http://127.0.0.1:5")
	t.Setenv(SoundCloudEnv, "http://127.0.0.1:6")
	t.Setenv(YouTubeEnv, "http://127.0.0.1:7")

	assert.Equal(t, Overrides{
		ListenBrainz: "http://127.0.0.1:1", Lastfm: "http://127.0.0.1:2", PlexTV: "http://127.0.0.1:3",
		RadioBrowser: "http://127.0.0.1:4", Google: "http://127.0.0.1:5",
		SoundCloud: "http://127.0.0.1:6", YouTube: "http://127.0.0.1:7", LoopbackMedia: true, NullAudio: true,
	}, Read())
}

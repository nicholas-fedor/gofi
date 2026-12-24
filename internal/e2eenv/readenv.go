// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2eenv

import "os"

// Read returns the overrides the environment of a gofi built for the end-to-end tests names.
//
// Returns:
//   - Overrides: the overrides.
func Read() Overrides {
	return Overrides{
		ListenBrainz: os.Getenv(ListenBrainzEnv),
		Lastfm:       os.Getenv(LastfmEnv),
		PlexTV:       os.Getenv(PlexTVEnv),
		RadioBrowser: os.Getenv(RadioBrowserEnv),
		Google:       os.Getenv(GoogleEnv),
		YouTube:      os.Getenv(YouTubeEnv),
		SoundCloud:   os.Getenv(SoundCloudEnv),
		// The tests' fake media server listens on the loopback address over plain http.
		LoopbackMedia: true,
		// The tests run on machines without an audio device.
		NullAudio: true,
	}
}

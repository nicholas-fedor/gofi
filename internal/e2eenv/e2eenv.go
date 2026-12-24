// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package e2eenv

// Overrides are what a gofi built for the end-to-end tests takes in place of the real services and
// devices, where an empty address means the real service.
type Overrides struct {
	// ListenBrainz is the API root of a fake ListenBrainz.
	ListenBrainz string
	// Lastfm is the API root of a fake Last.fm.
	Lastfm string
	// PlexTV is the address of a fake plex.tv.
	PlexTV string
	// RadioBrowser is the base URL of a fake radio-browser.info server.
	RadioBrowser string
	// Google is the base URL of a fake Google, which serves the sign-in and the YouTube Data API on
	// Google's paths.
	Google string
	// YouTube is the address of a fake YouTube, which answers the requests to its internal API.
	YouTube string
	// SoundCloud is the base URL of a fake SoundCloud, which serves the sign-in, the API, and the
	// streams on SoundCloud's paths.
	SoundCloud string
	// NullAudio plays into a null output that opens no device, on machines without one, always in
	// the e2e build and never elsewhere.
	NullAudio bool
	// LoopbackMedia lets YouTube fetch media over plain http from the loopback address, where the
	// tests' fake media server listens, always in the e2e build and never elsewhere.
	LoopbackMedia bool
}

// The variables a gofi built for the end-to-end tests reads.
const (
	// ListenBrainzEnv names the API root of a fake ListenBrainz.
	ListenBrainzEnv = "GOFI_E2E_LISTENBRAINZ_URL"
	// LastfmEnv names the API root of a fake Last.fm.
	LastfmEnv = "GOFI_E2E_LASTFM_URL"
	// PlexTVEnv names the address of a fake plex.tv.
	PlexTVEnv = "GOFI_E2E_PLEX_TV"
	// RadioBrowserEnv names the base URL of a fake radio-browser.info server.
	RadioBrowserEnv = "GOFI_E2E_RADIO_BROWSER"
	// GoogleEnv names the base URL of a fake Google.
	GoogleEnv = "GOFI_E2E_GOOGLE"
	// YouTubeEnv names the address of a fake YouTube.
	YouTubeEnv = "GOFI_E2E_YOUTUBE"
	// SoundCloudEnv names the base URL of a fake SoundCloud.
	SoundCloudEnv = "GOFI_E2E_SOUNDCLOUD"
)

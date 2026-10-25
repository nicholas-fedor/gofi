// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package e2eenv

// Overrides are what a gofi built for the end-to-end tests takes in place of the real services
// and devices. An empty address means the real service.
type Overrides struct {
	// ListenBrainz is the API root of a fake ListenBrainz.
	ListenBrainz string
	// Lastfm is the API root of a fake Last.fm.
	Lastfm string
}

// The variables a gofi built for the end-to-end tests reads.
const (
	// ListenBrainzEnv names the API root of a fake ListenBrainz.
	ListenBrainzEnv = "GOFI_E2E_LISTENBRAINZ_URL"
	// LastfmEnv names the API root of a fake Last.fm.
	LastfmEnv = "GOFI_E2E_LASTFM_URL"
)

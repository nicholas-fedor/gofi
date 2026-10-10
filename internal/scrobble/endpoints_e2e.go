// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package scrobble

import (
	"os"
)

// The variables that point a binary built with the e2e tag at fake services. Other builds
// never read them.
const (
	// e2eListenBrainz names the ListenBrainz API root.
	e2eListenBrainz = "GOFI_E2E_LISTENBRAINZ_URL"
	// e2eLastfm names the Last.fm API root.
	e2eLastfm = "GOFI_E2E_LASTFM_URL"
)

// DefaultEndpoints returns the API roots of ListenBrainz and Last.fm, or the fakes the
// GOFI_E2E_LISTENBRAINZ_URL and GOFI_E2E_LASTFM_URL variables name. Only binaries built with
// the e2e tag, which end-to-end tests run, read the variables.
//
// Returns:
//   - Endpoints: the API roots.
func DefaultEndpoints() Endpoints {
	ends := realEndpoints()

	if root := os.Getenv(e2eListenBrainz); root != "" {
		ends.ListenBrainz = root
	}

	if root := os.Getenv(e2eLastfm); root != "" {
		ends.Lastfm = root
	}

	return ends
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"cmp"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
)

// DefaultEndpoints returns the API roots of ListenBrainz and Last.fm.
//
// Returns:
//   - Endpoints: the API roots.
func DefaultEndpoints() Endpoints {
	return Endpoints{ListenBrainz: listenbrainz.DefaultURL, Lastfm: lastfm.DefaultURL}
}

// With returns the endpoints with each root that is given in place of its own, such as the
// fakes the end-to-end tests run.
//
// Parameters:
//   - listenBrainzRoot: the ListenBrainz API root to use, or "" to keep the one set.
//   - lastfmRoot: the Last.fm API root to use, or "" to keep the one set.
//
// Returns:
//   - Endpoints: the endpoints.
func (e Endpoints) With(listenBrainzRoot, lastfmRoot string) Endpoints {
	return Endpoints{ListenBrainz: cmp.Or(listenBrainzRoot, e.ListenBrainz), Lastfm: cmp.Or(lastfmRoot, e.Lastfm)}
}

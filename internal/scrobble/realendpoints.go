// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
)

// realEndpoints returns the API roots of the real services.
//
// Returns:
//   - Endpoints: the API roots.
func realEndpoints() Endpoints {
	return Endpoints{ListenBrainz: listenbrainz.DefaultURL, Lastfm: lastfm.DefaultURL}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package scrobble

// DefaultEndpoints returns the API roots of ListenBrainz and Last.fm.
//
// Returns:
//   - Endpoints: the API roots.
func DefaultEndpoints() Endpoints {
	return realEndpoints()
}

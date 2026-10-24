// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package youtube

import "net/url"

// trustedMedia reports whether gofi fetches media from an address itself: an https address on
// one of [mediaHosts].
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - bool: whether gofi fetches from it.
func trustedMedia(target *url.URL) bool {
	return target.Scheme == "https" && onMediaHost(target.Hostname())
}

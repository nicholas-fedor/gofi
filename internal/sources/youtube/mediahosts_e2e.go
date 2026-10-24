// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package youtube

import "net/url"

// e2eMediaHost is the address the end-to-end tests' fake media server listens on.
const e2eMediaHost = "127.0.0.1"

// trustedMedia reports whether gofi fetches media from an address itself: an https address on
// one of [mediaHosts], or, in a gofi built for the end-to-end tests, the fake media server on
// the loopback address over plain http.
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - bool: whether gofi fetches from it.
func trustedMedia(target *url.URL) bool {
	if target.Scheme == "http" && target.Hostname() == e2eMediaHost {
		return true
	}

	return target.Scheme == "https" && onMediaHost(target.Hostname())
}

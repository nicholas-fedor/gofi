// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Endpoints are where a YouTube source reaches its services besides yt-dlp. Only the end-to-end
// tests change them, to reach their fakes. The zero Endpoints are YouTube's and Google's own.
type Endpoints struct {
	// Google is the base URL of a server with Google's paths that the sign-in and the Data API
	// reach, or "" for Google.
	Google string
	// LoopbackMedia lets the source fetch media over plain http from the loopback address, where
	// the end-to-end tests serve it, beside YouTube's own hosts.
	LoopbackMedia bool
}

// loopbackMedia is the address the end-to-end tests' fake media server listens on.
const loopbackMedia = "127.0.0.1"

// trusts reports whether gofi fetches media from an address itself. That is an https address on
// one of YouTube's media hosts, or, with [Endpoints.LoopbackMedia] set, the loopback address
// over plain http.
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - bool: whether gofi fetches from it.
func (e Endpoints) trusts(target *url.URL) bool {
	if e.LoopbackMedia && target.Scheme == "http" && target.Hostname() == loopbackMedia {
		return true
	}

	return target.Scheme == "https" && httpx.InDomains(target.Hostname(), mediaHosts)
}

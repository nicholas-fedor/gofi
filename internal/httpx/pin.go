// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// pinned is a transport that sends only the requests whose address its allow takes.
type pinned struct {
	// next sends the requests allow takes.
	next http.RoundTripper
	// allow reports whether a request's address may be reached.
	allow func(target *url.URL) bool
}

// errOffHost is returned for a request a [Pinned] client refuses, because its address is off the
// hosts the service serves its media from.
var errOffHost = errors.New("refused an address off the hosts the service serves its media from")

// Pinned returns a copy of client that sends a request only to an address allow takes.
//
// Any other address is refused before anything is sent, with an error that includes its host. The
// check is made on each request the client sends:
//   - the first.
//   - each redirect it follows.
//   - each one a playlist names.
//
// It is for a service's own media, such as its covers and its streams' playlists and segments.
//
// Parameters:
//   - client: the HTTP client.
//   - allow: reports whether an address may be reached, such as an https address on one of the
//     service's hosts.
//
// Returns:
//   - *[http.Client]: the copy.
func Pinned(client *http.Client, allow func(target *url.URL) bool) *http.Client {
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}

	copied := *client

	copied.Transport = pinned{next: next, allow: allow}

	return &copied
}

// InDomains reports whether a host is one of domains or a subdomain of one, ignoring case.
//
// Parameters:
//   - host: the host, without a port.
//   - domains: the domains, in lower case, such as ytimg.com.
//
// Returns:
//   - bool: whether host is in one of the domains.
func InDomains(host string, domains []string) bool {
	host = strings.ToLower(host)

	return slices.ContainsFunc(domains, func(domain string) bool {
		return host == domain || strings.HasSuffix(host, "."+domain)
	})
}

// RoundTrip sends the request when its address may be reached.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: a refusal that includes the refused host, or the next transport's failure.
func (p pinned) RoundTrip(req *http.Request) (*http.Response, error) {
	if !p.allow(req.URL) {
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, fmt.Errorf("%w: %s", errOffHost, req.URL.Hostname())
	}

	return p.next.RoundTrip(req) //nolint:wrapcheck // The next transport's failure is the request's own.
}

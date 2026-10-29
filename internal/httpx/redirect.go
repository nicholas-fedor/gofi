// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// origin is the server a URL names: its host, and its port when that is not the default of its
// scheme. So http://music.example and https://music.example:443 name the same server.
type origin struct {
	// host is the host name or IP address, in lower case.
	host string
	// port is the port, or "" for the default port of the URL's scheme.
	port string
}

// maxRedirects is how many redirects a request follows, as net/http does by default.
const maxRedirects = 10

// The schemes of the addresses remote sources talk to.
const (
	// schemeHTTP is plain http.
	schemeHTTP = "http"
	// schemeHTTPS is https.
	schemeHTTPS = "https"
)

var (
	// ErrUnsafeRedirect is returned for a redirect that a [Guard] client refuses to follow,
	// because it leads to another server or from https to plain http.
	ErrUnsafeRedirect = errors.New("refused a redirect that would take credentials to another server or to plain http")
	// errRedirectLoop is returned once a request has followed 10 redirects.
	errRedirectLoop = errors.New("stopped after 10 redirects")
)

// Guard returns a copy of client for a source that sends credentials, which follows a redirect
// only on the server of the first request and never from https to plain http. A redirect may
// keep or upgrade the scheme, so http://music.example may move to https://music.example. Every
// other redirect fails with [ErrUnsafeRedirect] before anything is sent to its target.
//
// One rule covers every request, because a request's credentials can travel in ways net/http
// does not strip from a redirect:
//   - in a query string that the Location header repeats.
//   - in the Referer header, which holds the previous URL with its query.
//   - in a header of the source's own, such as X-Plex-Token.
//   - in a form body that a 307 or 308 redirect sends again.
//   - in the Authorization header, which net/http keeps on the same host name whatever the
//     scheme.
//
// Other users of client, such as radio streams, keep following redirects anywhere. A
// CheckRedirect that client already has still runs after the guard allows a redirect.
//
// Parameters:
//   - client: the HTTP client.
//
// Returns:
//   - *[http.Client]: the copy.
func Guard(client *http.Client) *http.Client {
	guarded := *client
	next := client.CheckRedirect

	guarded.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		err := checkRedirect(req, via)
		if err != nil {
			return err
		}

		if next != nil {
			return next(req, via)
		}

		return nil
	}

	return &guarded
}

// checkRedirect allows a redirect only on the server of the first request and within 10
// redirects. It refuses any step from https to plain http.
//
// Parameters:
//   - req: the request the redirect leads to.
//   - via: the requests made so far, oldest first.
//
// Returns:
//   - error: [ErrUnsafeRedirect] naming both addresses without their queries, a failure once
//     the request has followed 10 redirects, or nil.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}

	if len(via) >= maxRedirects {
		return errRedirectLoop
	}

	first, last, target := via[0].URL, via[len(via)-1].URL, req.URL

	downgrade := last.Scheme == schemeHTTPS && target.Scheme != schemeHTTPS

	if downgrade || originOf(target) != originOf(first) {
		return fmt.Errorf("%w: %s to %s", ErrUnsafeRedirect,
			RedactURL(last.String()), RedactURL(target.String()))
	}

	return nil
}

// originOf returns the server a URL names.
//
// Parameters:
//   - target: the URL.
//
// Returns:
//   - origin: its host and port, with the default port of its scheme left empty.
func originOf(target *url.URL) origin {
	port := target.Port()

	switch {
	case target.Scheme == schemeHTTP && port == "80", target.Scheme == schemeHTTPS && port == "443":
		port = ""
	default:
		// An explicit port other than the default names a server of its own.
	}

	return origin{host: strings.ToLower(target.Hostname()), port: port}
}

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
// scheme. By this definition, http://music.example and https://music.example:443 are the same
// server.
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

// refererHeader names the header net/http fills on a redirect with the previous address.
const refererHeader = "Referer"

var (
	// errUnsafeRedirect is returned for a redirect that a [Guard] client refuses to follow,
	// because it leads to another server or from https to plain http.
	errUnsafeRedirect = errors.New("refused a redirect that would take credentials to another server or to plain http")
	// errDowngradeRedirect is returned for a redirect from https to plain http that a [Private]
	// client refuses to follow.
	//
	// Its text includes neither address, since both can contain credentials.
	errDowngradeRedirect = errors.New("refused a redirect from https to plain http")
	// errRedirectLoop is returned once a request has followed 10 redirects.
	errRedirectLoop = errors.New("stopped after 10 redirects")
)

// Guard returns a copy of client for a source that sends credentials, which follows a redirect
// only on the server of the first request and never from https to plain http.
//
// A redirect may keep or upgrade the scheme, so http://music.example may move to
// https://music.example. Every other redirect fails before anything is sent to its target, with an
// error that includes both addresses.
//
// The same rule applies to each request, because a request's credentials can travel in ways
// net/http does not strip from a redirect:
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
//   - error: a refusal that includes both addresses without their queries, a failure once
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
		return fmt.Errorf("%w: %s to %s", errUnsafeRedirect,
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
		// A URL with an explicit port other than the default identifies a server of its own.
	}

	return origin{host: strings.ToLower(target.Hostname()), port: port}
}

// Private returns a copy of client for addresses that include credentials of their own, such as a
// private podcast feed with a token in its query string or its path, and the audio such a feed
// names. It follows redirects to any server, as podcast hosts and the networks that serve their
// files need. It sends no Referer header with them, which net/http fills with the previous
// address and its query string. It never follows one from https to plain http, where net/http
// keeps the Authorization header that user info in the address made. It stops after ten
// redirects. A CheckRedirect that client already has still runs after it allows a redirect.
//
// Parameters:
//   - client: the HTTP client.
//
// Returns:
//   - *[http.Client]: the copy.
func Private(client *http.Client) *http.Client {
	private := *client
	next := client.CheckRedirect

	private.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		req.Header.Del(refererHeader)

		err := checkPrivateRedirect(req, via)
		if err != nil {
			return err
		}

		if next != nil {
			return next(req, via)
		}

		return nil
	}

	return &private
}

// NoReferer returns a copy of client that sends no Referer header when it follows a redirect,
// which net/http fills with the previous address and its query string. A radio station's address
// can include a listener key in its query string. Unlike a [Private] client, it follows a redirect
// from https to plain http. Some stations' streams take one. It stops after ten redirects. A
// CheckRedirect that client already has still runs after it allows a redirect.
//
// Parameters:
//   - client: the HTTP client.
//
// Returns:
//   - *[http.Client]: the copy.
func NoReferer(client *http.Client) *http.Client {
	copied := *client
	next := client.CheckRedirect

	copied.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		req.Header.Del(refererHeader)

		if len(via) >= maxRedirects {
			return errRedirectLoop
		}

		if next != nil {
			return next(req, via)
		}

		return nil
	}

	return &copied
}

// checkPrivateRedirect allows a redirect to any server within 10 redirects, except one from
// https to plain http.
//
// Parameters:
//   - req: the request the redirect leads to.
//   - via: the requests made so far, oldest first.
//
// Returns:
//   - error: a refusal of a redirect to plain http, a failure once the request has followed 10 redirects, or
//     nil.
func checkPrivateRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}

	if len(via) >= maxRedirects {
		return errRedirectLoop
	}

	if via[len(via)-1].URL.Scheme == schemeHTTPS && req.URL.Scheme != schemeHTTPS {
		return errDowngradeRedirect
	}

	return nil
}

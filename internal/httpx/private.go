// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"net/http"
)

// refererHeader names the header net/http fills on a redirect with the previous address.
const refererHeader = "Referer"

// ErrDowngradeRedirect is returned for a redirect from https to plain http that a [Private]
// client refuses to follow. It names neither address, since both can carry credentials.
var ErrDowngradeRedirect = errors.New("refused a redirect from https to plain http")

// Private returns a copy of client for addresses that carry credentials of their own, such as a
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
// can carry a listener key there. Unlike a [Private] client, it follows a redirect from https to
// plain http. Some stations' streams take one. It stops after ten redirects. A CheckRedirect
// that client already has still runs after it allows a redirect.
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
//   - error: [ErrDowngradeRedirect], a failure once the request has followed 10 redirects, or
//     nil.
func checkPrivateRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}

	if len(via) >= maxRedirects {
		return errRedirectLoop
	}

	if via[len(via)-1].URL.Scheme == schemeHTTPS && req.URL.Scheme != schemeHTTPS {
		return ErrDowngradeRedirect
	}

	return nil
}

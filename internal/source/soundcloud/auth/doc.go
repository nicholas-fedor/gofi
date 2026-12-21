// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package auth signs in to a SoundCloud account through OAuth 2.1 with the user's own app.
//
// It uses the Authorization Code flow with PKCE (S256). The code comes back through a redirect to a
// loopback address on 127.0.0.1 that a [Listener] serves, or through the address the browser ended
// on, pasted by hand. Its [Client] renews the tokens of the [oauth.Session] that keeps an access
// token working.
//
// SoundCloud's refresh tokens are single use. Every renewal spends the one it sends and answers
// with a new one, which the session keeps before anything uses the new access token. An access
// token is kept in memory alone.
//
// The [Client] sends its grants through golang.org/x/oauth2, with the client ID and secret in the
// form. Every token, code, and verifier it returns or takes is a [secrets.Secret]. Every request
// goes through a client from [httpx.Guard].
//
// Every [*url.Error] is redacted before it is returned. An error quotes only SoundCloud's code from
// an error answer. That keeps tokens, codes, the client secret, and query strings out of the
// errors.
package auth

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package auth signs in to a SoundCloud account through OAuth 2.1 with the user's own app: the
// Authorization Code flow with PKCE (S256), a redirect to a loopback address on 127.0.0.1 that a
// [Listener] serves, or the address the browser ended on pasted by hand. Its [Client] renews the
// tokens of the [oauth.Session] that keeps an access token working.
//
// SoundCloud's refresh tokens are single use: every renewal spends the one it sends and answers
// with a new one, which the session keeps before anything uses the new access token. An access
// token lives in memory alone.
//
// Every token, code and verifier travels as a [secrets.Secret]. Every request goes through a
// client from [httpx.Guard], and every [*url.Error] is redacted before it is returned, so no
// error carries a token, a code, the client secret or a query string.
package auth

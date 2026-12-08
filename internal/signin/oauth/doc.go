// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package oauth keeps an OAuth 2.0 access token working for one signed-in account, whatever
// service signed it in. A [Session] renews the access token through the service's [Refresher].
// It renews a minute before the token expires, and once more when the service refuses it. One
// renewal runs at a time, so two calls never spend the same refresh token. When a service's
// answer to a renewal has a new refresh token, a [Keeper] keeps it before the new access token is
// handed out. SoundCloud answers every renewal that way.
//
// [Call] makes a call of golang.org/x/oauth2 to a service's OAuth endpoints, bounds each of its
// requests, and words its failures without quoting an answer. [Renew] spends a refresh token
// through it. [TokenOf] reads the tokens of a token endpoint's answer, and reads the count of
// seconds the answer gives so no server's number wraps into a time already past.
//
// Every token is passed as a [secrets.Secret]. An access token is kept in memory alone.
package oauth

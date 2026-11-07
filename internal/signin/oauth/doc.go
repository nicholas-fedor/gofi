// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package oauth keeps an OAuth 2.0 access token working for one signed-in account, whatever
// service signed it in. A [Session] renews the access token through the service's [Refresher].
// It renews a minute before the token expires, and once more when the service refuses it. One
// renewal runs at a time, so two calls never spend the same refresh token. When a service answers
// a renewal with a new refresh token, a [Keeper] keeps it before the new access token is handed
// out. SoundCloud answers every renewal that way.
//
// [NewToken] reads the tokens of a token endpoint's answer. [Seconds] reads the counts of seconds
// an answer gives, so no server's number wraps into a time already past.
//
// Every token travels as a [secrets.Secret]. An access token lives in memory alone.
package oauth

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package oauth keeps an OAuth 2.0 access token working for one signed-in account, whatever
// service signed it in. A [Session] renews the access token a minute before it expires, and once
// more when the service refuses it, through the service's [Refresher]. One renewal runs at a
// time, so two calls never spend the same refresh token. A service that answers a renewal with a
// new refresh token, as SoundCloud does every time, has it kept by a [Keeper] before the new
// access token is handed out.
//
// Every token travels as a [secrets.Secret]. An access token lives in memory alone.
package oauth

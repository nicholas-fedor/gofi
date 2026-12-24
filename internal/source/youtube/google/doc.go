// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package google signs in to a Google account through the OAuth 2.0 device flow and reads the
// account's YouTube library through the YouTube Data API v3.
//
// The OAuth client is the user's own, of the TVs and Limited Input devices type. It asks for the
// youtube.readonly scope alone, with no email or profile scope. golang.org/x/oauth2 runs the device
// flow and the renewals.
//
// Every token is passed as a [secrets.Secret], and the access token is stored in memory alone.
//
// Every request goes through a client from [httpx.Guard], and every [*url.Error] is redacted before
// it is returned. No error the package returns contains a token, the client secret, or a query
// string.
//
// Each call to the Data API costs one unit of the project's daily quota. One call reads the channel
// or the liked playlists, and one reads 50 playlists, 50 of a playlist's videos, or 50 of their
// lengths. The driver does not search through the Data API, which allows a project 100 searches a day.
package google

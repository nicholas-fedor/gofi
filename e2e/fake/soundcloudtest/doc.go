// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package soundcloudtest plays SoundCloud for tests. It plays these parts:
//   - the sign-in, with PKCE codes and refresh tokens that work once each.
//   - the API, with cursor paging, search, the account's likes, playlists and reposts, and the
//     streams of a small catalog.
//   - the CDN the stream links redirect to. It serves the audio in the formats of SoundCloud's
//     transcodings and refuses any request that has the account's token.
//
// The tests of the SoundCloud driver, the tests of the source commands and the end-to-end tests
// sign in to it and play from it.
package soundcloudtest

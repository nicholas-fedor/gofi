// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package soundcloudtest plays SoundCloud for tests: its sign-in, with PKCE codes and refresh
// tokens that work once each, its API, with cursor paging, search, the account's likes,
// playlists and reposts, and the streams of a small catalog, and the CDN its stream links
// redirect to, which serves the audio in the shapes SoundCloud's transcodings take and refuses
// any request that carries the account's token. Package soundcloud's tests, the source
// commands' tests and the end-to-end tests sign in to it and play from it.
package soundcloudtest

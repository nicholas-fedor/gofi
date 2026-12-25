// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package soundcloud plays, searches, and lists a SoundCloud account through SoundCloud's API,
// using the user's own app, which SoundCloud reviews before it works.
//
// A sign-in uses OAuth 2.0's authorization code flow with a proof key, which needs:
//   - a link to SoundCloud's sign-in page.
//   - a loopback redirect on [auth.RedirectURI] that gofi listens on.
//   - the address the browser ended on, pasted by hand when the browser runs on another machine.
//
// The app's client ID and client secret and the account's refresh token go to the secrets store,
// one item each, while the access token is kept in memory. Every renewal spends the refresh token
// and keeps the new one at once, in one place, which is [oauth.Session.Access].
//
// The Playlists view lists Likes, Reposts, and then the account's playlists, each read in cursor
// pages. Search reads /tracks and /playlists. A track's ref is its URN, such as
// soundcloud:tracks:123, and a playlist's is its URN or likes or reposts. Tracks SoundCloud serves
// only as a preview, or blocks, are listed with their [catalog.Availability] and not played.
//
// The playlists and their tracks are kept in memory for ten minutes, or until the source refreshes. A
// search always asks again.
//
// A track plays from GET /tracks/{urn}/streams as AAC over HLS in fragmented MP4, which ffmpeg
// decodes. It plays at 160 kbit/s, or else at 96 kbit/s.
//
// The stream links need the account's token and redirect to signed CDN addresses. gofi follows them
// by hand and fetches them without the token. A signed address is kept in memory for one open
// alone, and is never stored, logged, sent over IPC, or put in an error.
//
// A stream protected by DRM is refused, and so is any other encrypted stream.
//
// Seeks open the stream again at the HLS segment that holds the new position.
//
// Every request to SoundCloud's API and sign-in goes through a client from [httpx.Guard], and every
// [*url.Error] is redacted. An answer of HTTP 429, for the app's request rate or for its 15,000
// plays a day, fails with [auth.ErrRateLimited].
package soundcloud

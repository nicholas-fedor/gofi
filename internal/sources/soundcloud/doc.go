// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package soundcloud plays, searches and lists a SoundCloud account through SoundCloud's API,
// with the user's own app, which SoundCloud reviews before it works.
//
// A [Link] signs the account in, as package oauth does it: a link to SoundCloud's sign-in page,
// a loopback redirect on [RedirectURI] that gofi listens on, and the address the browser ended
// on pasted by hand when the browser runs on another machine. The app's client ID and client
// secret and the account's refresh token go to the secrets store, one item each, and the access
// token lives in memory. Every renewal spends the refresh token and keeps the new one at once,
// in one place, [oauth.Session.Access].
//
// The Playlists view lists Likes, Reposts, then the account's playlists, each read in cursor
// pages. Search reads /tracks and /playlists. A track's ref is its URN, such as
// soundcloud:tracks:123, and a playlist's is its URN or likes or reposts. Tracks SoundCloud
// serves only as a preview, or blocks, are listed with their [sources.Availability] and not
// played.
//
// A track plays from GET /tracks/{urn}/streams: a progressive MP3 when SoundCloud gives one,
// then MP3 over HLS, then AAC over HLS in fragmented MP4, which ffmpeg decodes. The stream
// links need the account's token and redirect to signed CDN addresses, which gofi follows by
// hand and fetches without the token. A signed address lives in memory for one open alone: it is
// never stored, logged, sent over IPC or put in an error. A stream that names a DRM key is
// refused, and so is any other encrypted stream. Seeks open the stream again at a byte offset of
// the progressive MP3, or at the HLS segment that holds the new position.
//
// Every request to SoundCloud's API and sign-in goes through a client from [httpx.Guard], every
// [*url.Error] is redacted, and an answer of HTTP 429, for the app's request rate or its 15,000
// plays a day, fails with [ErrRateLimited].
package soundcloud

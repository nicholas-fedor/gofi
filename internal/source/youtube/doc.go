// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube plays YouTube and YouTube Music through yt-dlp, which the user installs.
//
// Only the ytdlp files run yt-dlp, with fixed argument lists, "--" before every link or search
// term, its context, a cap on what it prints, and a Wait for every process. Search, playlists
// and links come from what yt-dlp prints as JSON. Playback resolves the video first: yt-dlp
// prints the chosen audio format's media URL and request headers without downloading, and gofi
// fetches the audio itself, without cookies, since the URL is signed, in ranges of at most 10 MB
// through a read-ahead, which ffmpeg decodes through stdin. A resolve takes yt-dlp a second or
// two, so the resolved format stays in memory, by video ID, until ten minutes before its URL
// expires, at most 64 of them, the oldest dropped first: an open, a seek and a renewal of the
// same video soon after run no yt-dlp, and a cached URL YouTube refuses is dropped and resolved
// once more. A warm, which the TUI asks for the row under the cursor, resolves into that cache
// ahead of the open, two at a time at most, and plays nothing. A video YouTube reports removed,
// private or blocked is marked unavailable for the session, as is one the Data API's listing
// leaves out, so the lists dim it and skip it and its opens fail at once, without yt-dlp. For a live stream, or a media
// request YouTube refuses or that fails, yt-dlp downloads the audio to its stdout instead, which
// goes through the same read-ahead. That download reads what the resolve printed on its stdin,
// through --load-info-json, so it extracts the video again only when YouTube refuses that, and
// with the source's browser cookies, yt-dlp sends the ones it holds for the media's host itself.
//
// A source reaches the user's account through browser cookies, through a Google account, through
// both, or as an anonymous viewer with neither. With browser cookies, every run that reaches
// YouTube passes yt-dlp --cookies-from-browser with the browser and profile the account records,
// so yt-dlp reads the browser's session itself and no cookie passes through gofi. With a Google
// account, the playlists come from the YouTube Data API through the user's own OAuth client,
// whose client ID, client secret and refresh token the secrets store keeps, one item each, since
// yt-dlp cannot sign in with OAuth. A Google account turned off keeps them there, unused, until it
// turns on again or is forgotten. With both, the playlists come from the Data API, Watch later
// and History, which the API cannot read, from the cookies, and search runs with the cookies.
// Playback resolves a video without the cookies first, since yt-dlp then reads no cookies and
// asks YouTube less, and with them only when YouTube asks to sign in, as for an age-restricted,
// members-only or private video or its check for bots, after which that video resolves with them
// for the session, and every video does for ten minutes after the bot check. No secret is ever
// passed to yt-dlp.
//
// The signed media URL lives in memory only, in the open that uses it and in the resolve cache
// until it expires. It is never written to disk, logged, sent over IPC or passed in argv: only
// the yt-dlp download that takes over from gofi's fetch reads it back, on its stdin. Every error
// names a link's host at most. Item refs are the video or playlist IDs.
package youtube

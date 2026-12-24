// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube plays YouTube and YouTube Music. It asks YouTube itself through [innertube.Client]
// and runs yt-dlp, which the user installs, for what YouTube does not answer.
//
// YouTube itself answers an anonymous viewer's searches, playlists, and links. yt-dlp reads them when
// that fails, and always for a source with browser cookies. yt-dlp is optional otherwise, and a video
// only it can play then fails with [toolchain.ErrNoYtdlp].
//
// The playlists and their videos are kept in memory for ten minutes, or until the source refreshes.
// A search always asks again.
//
// Only [ytdlp.Runner] runs yt-dlp. Each run has a fixed argument list, "--" before every link or
// search term, its context, a cap on what it prints, and a Wait for its process. gofi reads what
// yt-dlp prints as JSON.
//
// Playback resolves the video first. YouTube itself or yt-dlp gives the media URL and the request
// headers of the audio format. gofi fetches the audio itself through a read-ahead, in ranges of at
// most 10 MB, and ffmpeg decodes it through stdin.
//
// The fetch sends no cookies, since the URL is signed.
//
// The resolved format is cached in memory by video ID until ten minutes before its URL expires. The
// cache holds at most 64 formats and drops the one used longest ago first.
//
// An open, a seek, and a renewal of the same video soon after resolve nothing. A cached URL YouTube
// refuses is dropped and resolved once more.
//
// The TUI requests a warm of the row under the cursor. A warm resolves into that cache ahead of the
// open and plays nothing, and at most two warms run at a time.
//
// A video YouTube reports removed, private, or blocked is marked unavailable for the session, and
// so is one the Data API's listing leaves out. The lists dim and skip such a video, and its opens
// fail at once, without yt-dlp.
//
// yt-dlp downloads the audio to its stdout instead, through the same read-ahead, for a live stream,
// or a media request YouTube refuses or that fails. The download reads what the resolve printed on
// its stdin, through --load-info-json, so it extracts the video again only when YouTube refuses
// that.
//
// With the source's browser cookies, yt-dlp itself sends the ones it holds for the media's host.
//
// A source uses the user's account through browser cookies, through a Google account, or through
// both. With neither, it is an anonymous viewer.
//
// With browser cookies, every run that contacts YouTube passes yt-dlp --cookies-from-browser with
// the browser and profile the account records. yt-dlp then reads the browser's session itself, and
// no cookie passes through gofi.
//
// With a Google account, the playlists come from the YouTube Data API through the user's own OAuth
// client, since yt-dlp cannot sign in with OAuth. The secrets store keeps the client ID, client
// secret, and refresh token, one item each. A Google account turned off keeps them there unused
// until it turns on again or is forgotten.
//
// With both, the playlists come from the Data API, except Watch later and History, which come from
// the cookies because the API cannot read them. Search runs with the cookies.
//
// Playback resolves a video without the cookies first, since YouTube itself then answers and yt-dlp
// asks YouTube less. It resolves with them only when YouTube asks to sign in, such as for an
// age-restricted, members-only, or private video. After that, the video resolves with the cookies
// for the session, and after the bot check, every video does for ten minutes.
//
// No secret is ever passed to yt-dlp.
//
// The signed media URL is kept in memory only, in the open that uses it and in the resolve cache
// until it expires. It is never written to disk, logged, sent over IPC, or passed in argv. Only the
// yt-dlp download that takes over from gofi's fetch reads it back, on its stdin.
//
// An error includes at most the host of a link. Item refs are the video or playlist IDs.
package youtube

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube plays YouTube and YouTube Music through yt-dlp, which the user installs.
//
// Only the ytdlp files run yt-dlp, with fixed argument lists, "--" before every link or search
// term, its context, a cap on what it prints, and a Wait for every process. Search, playlists
// and links come from what yt-dlp prints as JSON. Playback resolves the video first: yt-dlp
// prints the chosen audio format's media URL and request headers without downloading, and gofi
// fetches the audio itself in ranges of at most 10 MB through a read-ahead, which ffmpeg decodes
// through stdin. When the media request needs cookies, or fails, yt-dlp downloads the audio to
// its stdout instead, which goes through the same read-ahead.
//
// A source reaches the user's account in one of three modes. With no account it reads YouTube as
// an anonymous viewer. With browser cookies, every run that reaches YouTube passes yt-dlp
// --cookies-from-browser with the browser and profile the account records, so yt-dlp reads the
// browser's session itself and no cookie passes through gofi. With a Google account, the library
// comes from the YouTube Data API through the user's own OAuth client, whose client ID, client
// secret and refresh token the secrets store keeps, while search and playback stay anonymous,
// since yt-dlp cannot sign in with OAuth. No secret is ever passed to yt-dlp.
//
// The signed media URL lives in memory for one open only. It is never stored, logged, sent over
// IPC or passed in argv, and every error names a link's host at most. Item refs are the video
// or playlist IDs.
package youtube

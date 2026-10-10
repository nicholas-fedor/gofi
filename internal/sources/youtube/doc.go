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
// The signed media URL lives in memory for one open only. It is never stored, logged, sent over
// IPC or passed in argv, and every error names a link's host at most. Item refs are the video
// or playlist IDs.
package youtube

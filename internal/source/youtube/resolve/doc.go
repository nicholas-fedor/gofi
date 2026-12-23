// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package resolve resolves a YouTube video, through yt-dlp, to the audio format that gofi plays,
// and keeps what it resolved.
//
// yt-dlp prints the chosen format's media URL and request headers without downloading. Because a
// resolve takes yt-dlp a second or two, the format is cached in memory by video ID until ten
// minutes before its URL expires. The cache holds at most 64 formats and drops the oldest first.
//
// At most two warms resolve at a time, and a video resolving already is waited on rather than
// resolved twice.
//
// A video YouTube reports removed, private, or blocked is marked unavailable for the session.
//
// A source with browser cookies resolves a video without them first, and with them only when
// YouTube asks to sign in or checks for bots. A video the cookies resolved resolves with them for
// the session, and every video does for ten minutes after the bot check.
//
// When DNS has no address for the media URL's host, the URL moves to another host that YouTube names
// for the same file.
//
// The signed URL is stored in memory only, and an error includes a link's host at most.
package resolve

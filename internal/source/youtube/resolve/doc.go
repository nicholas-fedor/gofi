// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package resolve resolves a YouTube video to the audio format that gofi plays, and keeps what it
// resolved.
//
// It asks YouTube itself first, which takes well under a second. YouTube refuses the rest of some files
// partway, and the resolver takes a file only when YouTube serves its last bytes. An Opus file comes
// before an AAC file.
//
// yt-dlp resolves the video when YouTube itself gives no such file, which takes a few seconds. It also
// resolves a live stream, a video that needs an account, and for the session a video whose URL YouTube
// refused.
//
// The format is cached in memory by video ID until ten minutes before its URL expires. The cache holds
// at most 64 formats and drops the one used longest ago first.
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

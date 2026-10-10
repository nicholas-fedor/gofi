// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package hls reads an HTTP Live Streaming audio stream (RFC 8216) as one continuous stream of
// bytes, for a decoder to read like a file. It parses master and media playlists, picks the
// audio variant with the highest bandwidth, follows a live playlist by reloading it at its
// target duration, and fetches the media segments in order through the caller's HTTP client.
//
// The segments it joins are packed audio, AAC in ADTS or MP3, with the ID3 tag at the start of
// each segment stripped, or MPEG-TS carrying AAC. The ID3 tags and the titles of the EXTINF
// tags give the titles of what plays. A stream that encrypts its segments, or that sends
// fragmented MP4 segments, is refused with [ErrEncrypted] or [ErrFragmentedMP4], since gofi
// does not decrypt and cannot read fragmented MP4 from a pipe.
//
// Every request runs on the goroutine that calls [Stream.Read], usually a read-ahead's, so the
// package starts no goroutine of its own and the audio thread never waits on it.
package hls

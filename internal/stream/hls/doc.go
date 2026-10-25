// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package hls reads an HTTP Live Streaming audio stream (RFC 8216) as one continuous stream of
// bytes, for a decoder to read like a file. It parses master and media playlists, picks the
// audio variant with the highest bandwidth, follows a live playlist by reloading it at its
// target duration, and fetches the media segments in order through the caller's HTTP client.
//
// The segments it joins are packed audio, AAC in ADTS or MP3, with the ID3 tag at the start of
// each segment stripped, or MPEG-TS carrying AAC. The ID3 tags and the titles of the EXTINF
// tags give the titles of what plays. A stream that encrypts its segments is refused with
// [ErrEncrypted], since gofi does not decrypt, and one whose key names a DRM system also
// matches [ErrDRM].
//
// A caller that asks for it with [Options.Fragmented] also reads a playlist that ends whose
// segments are fragmented MP4, such as an on-demand track's: the initialization section its
// EXT-X-MAP tag names comes first, then the segments, which ffmpeg reads from a pipe as one
// fragmented MP4 file. Other streams of fragmented MP4 are refused with [ErrFragmentedMP4].
// [Options.Start] starts a playlist that ends at the segment that holds a time, for a seek.
//
// Every request runs on the goroutine that calls [Stream.Read], usually a read-ahead's, so the
// package starts no goroutine of its own and the audio thread never waits on it.
package hls

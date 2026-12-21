// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package seek opens a remote audio file at an offset by fetching byte ranges of it, for seeking in
// a song a media server streams forward only, or in a YouTube video's audio.
//
// It reads the file's header and works out the byte where the offset lies. It fetches the file from
// there and puts a header in front, which lets a decoder read the range as a file of its own.
//
// [Find] works out the plan alone, for a source that fetches the file its own way.
//
// The strategy depends on the codec:
//
//   - WAV is exact. The offset becomes a byte from the frame size, and the header in front is
//     the file's own with its sizes cut to the range.
//   - FLAC is exact. The SEEKTABLE gives the frame at or before the offset, and the header in front
//     is the STREAMINFO block. The caller decodes and drops the frames up to the offset. A file
//     without a SEEKTABLE cannot be spliced, because finding a frame without one means reading the
//     file up to it.
//   - MPEG audio of any layer, such as MP3 or MP2, is close, to within a frame or two. The range
//     starts as many frames before the offset as the decoder needs to refill its bit reservoir and
//     filterbanks, a number the first frame's header gives. The Xing table of contents of a
//     variable-bitrate file, or the bitrate of a constant-bitrate one, gives the byte. The range
//     starts at a frame header that the next frame's header confirms. The caller decodes and drops
//     the frames before the offset.
//   - WebM and fragmented MP4 start at a Cluster or fragment: the last one at or before the offset
//     that the file's Cues or sidx name. The header in front is the file's own, up to its first
//     Cluster or the end of its moov box. A WebM file's Cues past its start are fetched from where
//     its SeekHead says. A file whose index names no such point opens from its start.
//
// Other formats, such as Ogg Vorbis and those only ffmpeg decodes, cannot be spliced. Their sources
// fall back to a server's time offset where the server has one. Every fetch runs on the caller's
// goroutine, never on the audio thread, and the range is read ahead.
package seek

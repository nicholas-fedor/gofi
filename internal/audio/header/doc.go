// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package header reads how an audio file is encoded from its stream header, without decoding
// any audio. It recognizes FLAC, WAV, MP3, Ogg Vorbis, Ogg Opus, and ALAC and AAC in MP4
// files.
//
// A probe reads at most a few KB through [io.ReaderAt] and jumps over everything that is not a
// header. So it costs the same for a three-minute track and a three-hour one. It never runs
// ffmpeg and never calls back into playback, so the library scanner can probe every file it
// indexes.
//
// It is also the one place that knows the stream layouts the decoders and the seeks read by: an
// Ogg page ([ParseOggPage]) and the codec its first packet names ([OggCodec]), and a layer III
// frame that the next one confirms ([FindMPEGFrame]).
package header

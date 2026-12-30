// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package header reads how an audio file is encoded from its stream header, without decoding any
// audio. It recognizes FLAC, WAV, MPEG audio of every layer, Vorbis, Opus, and FLAC in Ogg, and
// ALAC and AAC in MP4 files.
//
// A probe reads at most a few KB through [io.ReaderAt] and jumps over everything that is not a
// header, which costs the same for a three-minute track and a three-hour one. It does not run
// ffmpeg or call back into playback, so the library scanner can probe every file it indexes.
//
// It is also the one place that knows the Ogg layouts the decoders and the seeks read by. Those
// are an Ogg page ([ParseOggPage] and [ReadOggPage]) and the codec its first packet names
// ([OggCodec]). [Sniff] names the codec of a FLAC or Ogg file from its first bytes.
package header

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package check checks the headers a decoder sizes its reads and tables by, before the decoder
// reads them.
//
// [WAV] walks a WAV file's chunks to its samples, and [Ogg] checks the Vorbis setup header of each
// logical stream of an Ogg file or stream as it passes, each handing back the audio from its start.
// [PlaysRate] bounds the sample rate a stream may declare, and [Channels] is how many channels
// every decoded stream gives.
//
// A checked Ogg stream is read on the audio thread's behalf, so the checks do no network I/O and no
// logging, and fail a read with a bare [io.EOF] at the end of the stream.
package check

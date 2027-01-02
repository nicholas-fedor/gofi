// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package decode turns the encoded audio of a stream into stereo frames.
//
// [Decode] decodes MP3, FLAC, Vorbis, and WAV natively. FLAC plays in its own container and in Ogg.
// Decode checks the headers a decoder would read unsafely, and takes ownership of the stream it is
// given.
//
// [NewBuffered] decodes a remote track ahead of the audio thread, so a server that stalls plays
// silence rather than holding up the device. [NewLive] does the same for a live stream and redials
// it when its connection drops.
//
// [Guard] turns a decoder's panic into its failure. A malformed file then ends its track instead of
// stopping gofi.
package decode

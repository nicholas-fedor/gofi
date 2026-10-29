// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package decode turns the encoded audio of a stream into stereo frames. [Decode] decodes MP3,
// FLAC, Vorbis and WAV natively, after it checks the headers a decoder would read unsafely. It
// takes ownership of the stream it is given. [NewLive] decodes a live stream ahead of the audio
// thread and redials it when its connection drops. [Guard] turns a decoder's panic into its
// failure, so a malformed file ends its track rather than gofi.
package decode

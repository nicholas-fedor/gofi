// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package output plays frames on the audio device.
//
// A [Sink] is one device stream of float32 stereo frames. It is opened once per process and pulls
// frames from a [FrameSource].
//
// [Fixed] plays at one rate through oto, [Following] reopens its PulseAudio stream at each track's
// own rate, and [Null] plays to nowhere at the pace a device would.
//
// The sink is driven only by the playback controller. The frame source runs on the sink's read
// goroutine, so frame sources follow the audio thread rules in internal/audio/AGENTS.md.
package output

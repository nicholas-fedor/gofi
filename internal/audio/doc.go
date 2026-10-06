// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package audio turns decoded tracks into sound.
//
// The output stage is a [Sink]: a single float32 stereo device stream that is opened once per
// process and pulls frames from a [FrameSource]. The sink is driven only by the playback
// controller, and the frame source runs on the sink's read goroutine, so frame sources follow the
// audio thread rules in AGENTS.md.
package audio

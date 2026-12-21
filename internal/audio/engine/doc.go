// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package engine turns decoded tracks into the frames an output plays.
//
// Its [Engine] streams the current track and enqueues the next one for gapless playback, and
// applies ReplayGain with a short ramp. For an output that follows the rates, it plays each track
// at its own rate. For an output that keeps one rate, it plays each track resampled to that rate.
package engine

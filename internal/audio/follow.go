// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

var _ output.RateFollower = (*Engine)(nil)

// NewFollowingEngine returns an idle engine that plays each track at its own rate, for a sink
// that switches the output's rate between tracks. A track at a rate outside 8 kHz to 384 kHz
// plays resampled to [DefaultSampleRate]. Tracks at one rate play gaplessly, and the output
// switches before a track at another rate.
//
// Parameters:
//   - rate: the rate the output runs at when the engine starts.
//
// Returns:
//   - *Engine: the engine.
func NewFollowingEngine(rate int) *Engine {
	return &Engine{
		events:     make(chan struct{}, 1),
		cur:        nil,
		next:       nil,
		finished:   nil,
		segments:   nil,
		written:    0,
		pending:    0,
		nextOffset: 0,
		rate:       rate,
		want:       0,
		held:       0,
		mu:         sync.Mutex{},
		follow:     true,
	}
}

// Follows reports whether the engine plays each track at its own rate.
//
// Returns:
//   - bool: true for an engine [NewFollowingEngine] returned.
func (e *Engine) Follows() bool {
	return e.follow
}

// Rate returns the rate the output runs at.
//
// Returns:
//   - int: the rate in frames per second.
func (e *Engine) Rate() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.rate
}

// SetRate takes the rate the output runs at now. The current track that waited for the switch
// starts being heard from the next frame. An output that opened at another rate than the one the
// track wanted plays the track resampled to it.
//
// Parameters:
//   - rate: the output's rate.
func (e *Engine) SetRate(rate int) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.rate = rate

	if e.want == 0 {
		return
	}

	e.want = 0

	if e.cur == nil {
		return
	}

	if e.cur.rate != rate {
		e.cur.rate = rate
		resampleTrack(e.cur)
	}

	// The silence streamed while the output switched is not part of the track.
	if last := len(e.segments) - 1; last >= 0 && e.segments[last].track == e.cur {
		e.segments[last].start, e.segments[last].rate = e.cursorLocked(), rate
	}
}

// WantRate returns the rate the output must switch to before the current track plays.
//
// Returns:
//   - int: the rate, or 0 when the output runs at the current track's rate or nothing plays.
func (e *Engine) WantRate() int {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.want
}

// wantLocked asks for the current track's rate, when the engine follows the tracks' rates and
// the output runs at another one.
func (e *Engine) wantLocked() {
	e.want = 0

	if e.follow && e.cur != nil && e.cur.rate != e.rate {
		e.want = e.cur.rate
	}
}

// rateOf returns the rate a track plays at.
//
// Parameters:
//   - track: the track, or nil.
//
// Returns:
//   - int: the rate, or 0 for no track.
func rateOf(track *Track) int {
	if track == nil {
		return 0
	}

	return track.rate
}

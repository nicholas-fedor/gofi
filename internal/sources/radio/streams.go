// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Streams passes what each station says about its stream when it opens, from the source to
// whoever records it. Set never blocks, so [Source.Open] can call it on the playback
// controller's goroutine, which must not wait on anyone.
//
// Reports wait per station: the controller opens the next entry's stream right after the
// current one's, for gapless playback, and the second report must not replace the first before
// it is read. A station's newer report replaces its older one.
type Streams struct {
	// signal wakes Next. It holds at most one wake-up.
	signal chan struct{}
	// pending holds the reports not yet read, oldest first, one per station.
	pending []streamReport
	// mu guards pending.
	mu sync.Mutex
}

// streamReport is what one station said about its stream.
type streamReport struct {
	// ref is the station's stream URL.
	ref string
	// stream is what the station said.
	stream playback.Stream
}

// NewStreams returns an empty report box.
//
// Returns:
//   - *Streams: the box.
func NewStreams() *Streams {
	return &Streams{signal: make(chan struct{}, 1), pending: nil, mu: sync.Mutex{}}
}

// Next waits for the oldest report not yet read.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - string: the station's stream URL.
//   - playback.Stream: what the station said.
//   - bool: false when ctx ended first.
func (s *Streams) Next(ctx context.Context) (string, playback.Stream, bool) {
	for {
		select {
		case <-ctx.Done():
			return "", playback.Stream{}, false
		case <-s.signal:
		}

		report, ok := s.take()
		if ok {
			return report.ref, report.stream, true
		}
	}
}

// Set records what a station said about its stream and wakes Next, without blocking.
//
// Parameters:
//   - ref: the station's stream URL.
//   - stream: what the station said.
func (s *Streams) Set(ref string, stream playback.Stream) {
	s.mu.Lock()

	i := slices.IndexFunc(s.pending, func(report streamReport) bool { return report.ref == ref })
	if i >= 0 {
		s.pending[i].stream = stream
	} else {
		s.pending = append(s.pending, streamReport{ref: ref, stream: stream})
	}

	s.mu.Unlock()

	s.wake()
}

// take removes the oldest report, and leaves a wake-up for the next one when more wait.
//
// Returns:
//   - streamReport: the report.
//   - bool: false when none waits.
func (s *Streams) take() (streamReport, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.pending) == 0 {
		return streamReport{ref: "", stream: playback.Stream{}}, false
	}

	report := s.pending[0]

	s.pending = slices.Delete(s.pending, 0, 1)

	if len(s.pending) > 0 {
		s.wake()
	}

	return report, true
}

// wake leaves a wake-up for Next, without blocking.
func (s *Streams) wake() {
	select {
	case s.signal <- struct{}{}:
	default:
		// A wake-up is already waiting, and Next reads every pending report.
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// queue takes in a loaded playlist. It keeps its target duration and whether it ends, and queues
// its segments, from an index on, that come after the last one queued.
//
// Parameters:
//   - list: the playlist.
//   - from: the index of the first segment to consider. For a first load of a live playlist, that
//     is its live edge, about three target durations from its end. For one that ends, it is its
//     start.
//
// Returns:
//   - bool: whether any segment was queued.
func (s *Stream) queue(list *playlist.Media, from int) bool {
	s.ended, s.target = list.Ended, list.Target

	queued := false

	for _, next := range list.Segments[from:] {
		if next.Sequence < s.next {
			continue
		}

		s.pending = append(s.pending, next)
		s.next, queued = next.Sequence+1, true
	}

	return queued
}

// startAt returns where reading starts in a stream's first playlist. That is the live edge of a
// live one, about three target durations from its end, or the start of one that ends.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - int: the index of the first segment to read.
func startAt(list *playlist.Media) int {
	if list.Ended {
		return 0
	}

	return liveEdge(list.Segments, list.Target)
}

// startFrom returns where reading starts in a playlist that ends for a start partway through. That
// is the segment that contains at, or the last segment for a time past the end.
//
// Parameters:
//   - segments: the playlist's segments.
//   - at: where to start, or 0 for the start.
//
// Returns:
//   - int: the index of the first segment to read.
//   - [time.Duration]: where that segment starts in the playlist.
func startFrom(segments []playlist.Segment, at time.Duration) (int, time.Duration) {
	var begins time.Duration

	for i, next := range segments {
		if at < begins+next.Duration || i == len(segments)-1 {
			return i, begins
		}

		begins += next.Duration
	}

	return 0, 0
}

// playLength adds up how long a playlist's segments play.
//
// Parameters:
//   - segments: the segments.
//
// Returns:
//   - [time.Duration]: the total.
func playLength(segments []playlist.Segment) time.Duration {
	var total time.Duration

	for _, next := range segments {
		total += next.Duration
	}

	return total
}

// reload loads the playlist again once the wait since the last load has passed.
//
// That is the target duration after a load that found new segments and half of it after one that
// did not. A live playlist that gains no segment for 4 target durations has stalled. Its stream
// gives up so it can be opened again.
//
// Returns:
//   - error: the failure of a live playlist that stopped growing, an error after Close, or the
//     failure to load the playlist.
func (s *Stream) reload() error {
	err := s.sleepUntil(s.loaded.Add(s.wait))
	if err != nil {
		return err
	}

	s.loaded = time.Now()

	list, err := s.fetchMedia(s.playlist)
	if err != nil {
		return fmt.Errorf("reload playlist: %w", err)
	}

	if s.queue(list, 0) {
		s.grew, s.wait = s.loaded, s.target

		return nil
	}

	s.wait = s.target / halfTarget

	if !s.ended && s.loaded.Sub(s.grew) >= staleTargets*s.target {
		return fmt.Errorf("%w: no new segment for %s", errStale, s.loaded.Sub(s.grew).Round(time.Second))
	}

	return nil
}

// sleepUntil waits until a time, or until the stream closes.
//
// Parameters:
//   - due: when the wait ends.
//
// Returns:
//   - error: the closed-stream failure when the stream closed first.
func (s *Stream) sleepUntil(due time.Time) error {
	timer := time.NewTimer(time.Until(due))
	defer timer.Stop()

	select {
	case <-s.ctx.Done():
		return errClosed
	case <-timer.C:
		return nil
	}
}

// liveEdge returns where reading starts in a live playlist. That is the latest segment that starts
// at least 3 target durations from the playlist's end, or its first segment when the playlist is
// shorter.
//
// Parameters:
//   - segments: the playlist's segments.
//   - target: its target duration.
//
// Returns:
//   - int: the index of the segment.
func liveEdge(segments []playlist.Segment, target time.Duration) int {
	var held time.Duration

	for i, segment := range slices.Backward(segments) {
		held += segment.Duration
		if held >= edgeTargets*target {
			return i
		}
	}

	return 0
}

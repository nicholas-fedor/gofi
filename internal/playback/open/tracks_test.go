// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"maps"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
)

// closingStream is a stream with no frames that notes whether the context it was opened under was
// still live.
type closingStream struct {
	// ctx is the context the stream was opened under.
	ctx context.Context //nolint:containedctx // The stream reports on the context it opened under.
	// live receives whether ctx was still live as the stream closed.
	live chan bool
}

// Stream yields nothing.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func (*closingStream) Stream([][2]float64) (int, bool) { return 0, false }

// Err reports no failure.
//
// Returns:
//   - error: always nil.
func (*closingStream) Err() error { return nil }

// Len reports no frames.
//
// Returns:
//   - int: always 0.
func (*closingStream) Len() int { return 0 }

// Position reports the start.
//
// Returns:
//   - int: always 0.
func (*closingStream) Position() int { return 0 }

// Seek does nothing.
//
// Returns:
//   - error: always nil.
func (*closingStream) Seek(int) error { return nil }

// Close notes whether the stream's context was still live.
//
// Returns:
//   - error: always nil.
func (s *closingStream) Close() error {
	s.live <- s.ctx.Err() == nil

	return nil
}

// newClosingTrack returns a track over a closingStream opened under a context of its own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *engine.Track: the track.
//   - context.Context: the context its stream was opened under.
//   - context.CancelFunc: ends that context.
//   - chan bool: receives whether the context was live as the stream closed.
func newClosingTrack(t *testing.T) (*engine.Track, context.Context, context.CancelFunc, chan bool) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	live := make(chan bool, 1)
	track := engine.NewTrack(&decode.Decoded{Stream: &closingStream{ctx: ctx, live: live}}, 1)

	return track, ctx, cancel, live
}

// TestTracksAdd covers the entry each loaded track plays, which reads back, and an unknown track,
// which plays none. All lists every track.
func TestTracksAdd(t *testing.T) {
	t.Parallel()

	tracks := NewTracks(&sync.WaitGroup{})
	first, _, cancelFirst, _ := newClosingTrack(t)
	second, _, cancelSecond, _ := newClosingTrack(t)

	tracks.Add(first, 1, cancelFirst)
	tracks.Add(second, 2, cancelSecond)

	assert.Equal(t, uint64(1), tracks.ID(first))
	assert.Zero(t, tracks.ID(engine.NewTrack(nil, 1)), "an unknown track plays no entry")
	assert.Equal(t, map[*engine.Track]uint64{first: 1, second: 2}, maps.Collect(tracks.All()))
}

// TestTracksRetire covers a finished track, which closes on a worker while its stream's context is
// live, before that context ends. It stays mapped to its entry until a prune finds it unheard, and
// a prune forgets only the retired tracks nobody hears.
func TestTracksRetire(t *testing.T) {
	t.Parallel()

	var workers sync.WaitGroup

	tracks := NewTracks(&workers)
	heard, _, cancelHeard, liveHeard := newClosingTrack(t)
	tail, tailCtx, cancelTail, liveTail := newClosingTrack(t)
	playing, _, cancelPlaying, _ := newClosingTrack(t)

	tracks.Add(heard, 1, cancelHeard)
	tracks.Add(tail, 2, cancelTail)
	tracks.Add(playing, 3, cancelPlaying)

	tracks.Retire(heard)
	tracks.Retire(tail)
	workers.Wait()

	require.True(t, <-liveHeard, "the track closes before its context ends")
	require.True(t, <-liveTail)
	require.Error(t, tailCtx.Err(), "the context ends once the track has closed")

	var forgotten []*engine.Track

	tracks.Prune(tail, func(track *engine.Track) { forgotten = append(forgotten, track) })

	assert.Equal(t, []*engine.Track{heard}, forgotten, "only the retired track nobody hears is forgotten")
	assert.Zero(t, tracks.ID(heard))
	assert.Equal(t, uint64(2), tracks.ID(tail), "a retired track holds its entry through its tail")
	assert.Equal(t, uint64(3), tracks.ID(playing), "a track still playing is never pruned")
}

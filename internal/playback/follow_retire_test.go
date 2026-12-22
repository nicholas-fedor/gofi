// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// contextOpener opens the fake's tracks with streams that note whether the context it was opened
// under had ended yet.
type contextOpener struct {
	*fakeOpener

	// done holds the done channel of the context each ref's stream was opened under.
	done map[string]<-chan struct{}
	// live names the refs whose stream closed while its context was still live.
	live map[string]bool
	// mu guards done and live.
	mu sync.Mutex
}

// contextStream is a seqStream that notes on its opener whether its context had ended.
type contextStream struct {
	*seqStream

	// ctx is the context the stream was opened under.
	ctx context.Context //nolint:containedctx // The stream reports on the context it opened under.
	// notes is the opener the stream reports to.
	notes *contextOpener
}

// TestRetiredTrackHoldsThroughTail covers a track the engine finished decoding while its last
// frames still wait in the device's buffer. Its entry is still current and its gain shows until
// the device plays those frames. Then the controller forgets the track's entry and gain.
func TestRetiredTrackHoldsThroughTail(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(100, "a", "b"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeTrack, Preamp: 0, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []queue.Item{onAlbum("a", "", dbGain(-6, 0)), onAlbum("b", "", dbGain(-3, 0))}, 0))

	st := h.settle(t)
	first := st.Queue[0].ID

	// The device has played 70 frames of a and has its last 30 buffered, while the engine decodes
	// b.
	h.sink.Advance(70)

	st = h.settle(t)
	tail := h.heard(t)

	require.NotNil(t, tail)
	assert.Equal(t, "a", current(&st), "the finished track's entry is current through its tail")
	assert.InDelta(t, -6, st.Gain.DB, 0, "the finished track's gain shows through its tail")

	id, gain := h.tracked(t, tail)
	assert.Equal(t, first, id)
	assert.InDelta(t, -6, gain.DB, 0)

	h.sink.Advance(40)

	st = h.settle(t)
	assert.Equal(t, "b", current(&st))
	assert.InDelta(t, -3, st.Gain.DB, 0)

	id, gain = h.tracked(t, tail)
	assert.Zero(t, id, "the heard track's entry is forgotten")
	assert.Equal(t, replaygain.Applied{}, gain, "the heard track's gain is forgotten")
}

// Open opens the fake's track and notes the context it opens under.
//
// Parameters:
//   - ctx: the context to note.
//   - item: the item to open.
//
// Returns:
//   - *decode.Decoded: the decoder.
//   - error: the open failure.
func (c *contextOpener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	dec, err := c.fakeOpener.Open(ctx, item)
	if err != nil {
		return nil, err
	}

	stream, ok := dec.Stream.(*seqStream)
	if !ok {
		return nil, errMissing
	}

	c.mu.Lock()
	c.done[item.Ref] = ctx.Done()
	c.mu.Unlock()

	dec.Stream = &contextStream{seqStream: stream, ctx: ctx, notes: c}

	return dec, nil
}

// Close notes whether the stream's context was still live and then closes the stream.
//
// Returns:
//   - error: the stream's close failure.
func (s *contextStream) Close() error {
	s.notes.mu.Lock()
	s.notes.live[s.ref] = s.ctx.Err() == nil
	s.notes.mu.Unlock()

	return s.seqStream.Close()
}

// TestCloseBeforeStreamContextEnds covers a finished track's close. The decoder closes while the
// context its stream was opened under is still live, which lets the stream end its own way, and
// that context ends once the close returns.
func TestCloseBeforeStreamContextEnds(t *testing.T) {
	t.Parallel()

	opener := &contextOpener{
		fakeOpener: &fakeOpener{frames: map[string]int{"a": 100, "b": 1000}},
		done:       map[string]<-chan struct{}{}, live: map[string]bool{},
	}
	h := newHarnessFor(t, opener, opener.fakeOpener)

	require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
	h.play(t, 300)

	require.Eventually(t, func() bool {
		done, _, ended := opener.closed("a")

		return done && ended
	}, eventually, time.Millisecond, "the finished track closes, then its context ends")

	_, live, _ := opener.closed("a")
	assert.True(t, live, "the track closes before its context ends")
}

// heard returns the track the device plays now, or nil when none.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *engine.Track: the track.
func (h *harness) heard(t *testing.T) *engine.Track {
	t.Helper()

	var track *engine.Track

	require.NoError(t, h.c.view(t.Context(), func(context.Context) error {
		track = h.c.engine.Position(h.c.sink.Buffered()).Track

		return nil
	}))

	return track
}

// tracked returns the entry ID and the gain the controller keeps for track, which are zero for a
// track it does not know.
//
// Parameters:
//   - t: the test.
//   - track: the track.
//
// Returns:
//   - uint64: the entry the track plays.
//   - replaygain.Applied: the gain the track plays at.
func (h *harness) tracked(t *testing.T, track *engine.Track) (uint64, replaygain.Applied) {
	t.Helper()

	var (
		id   uint64
		gain replaygain.Applied
	)

	require.NoError(t, h.c.view(t.Context(), func(context.Context) error {
		id, gain = h.c.tracks.ID(track), h.c.gains.Of(track)

		return nil
	}))

	return id, gain
}

// closed reports whether ref's stream has closed, whether its context was live then, and whether
// that context has ended now.
//
// Parameters:
//   - ref: the track's ref.
//
// Returns:
//   - bool: whether the stream has closed.
//   - bool: whether the context was live at the close.
//   - bool: whether the context has ended now.
func (c *contextOpener) closed(ref string) (bool, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	live, closed := c.live[ref]
	ended := false

	if done := c.done[ref]; done != nil {
		select {
		case <-done:
			ended = true
		default:
		}
	}

	return closed, live, ended
}

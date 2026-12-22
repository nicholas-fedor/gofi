// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// jobRate makes one frame of the fake streams one millisecond.
const jobRate = 1000

// Failures the fakes return.
var (
	// errSeek is the failure of a seek that fails partway.
	errSeek = errors.New("seek failed partway")
	// errMissing is returned by countingOpener for a ref it does not know.
	errMissing = errors.New("missing")
)

// countingOpener opens synthetic tracks by ref and counts opens and closes.
type countingOpener struct {
	// frames is each ref's length in frames.
	frames map[string]int
	// remote names refs that stream from a server, so they cannot seek in place.
	remote map[string]bool
	// opened counts the opens.
	opened int
	// closed counts the closes.
	closed int
	// mu guards opened and closed.
	mu sync.Mutex
}

// frameStream yields a synthetic track's frames and counts its close on its opener.
type frameStream struct {
	// opener counts the close.
	opener *countingOpener
	// frames is the track's length.
	frames int
	// pos is the read position.
	pos int
}

// failingSeek is a stream that says it can seek, yet every seek fails.
type failingSeek struct {
	*frameStream
}

// seekFailOpener opens through countingOpener streams whose seeks fail.
type seekFailOpener struct {
	*countingOpener
}

// panicReopener is an opener whose opens partway through panic.
type panicReopener struct {
	countingOpener
}

// Open returns a stream for the item's ref, seekable unless the ref is remote, or errMissing for
// an unknown ref.
//
// Parameters:
//   - item: the item to open.
//
// Returns:
//   - *decode.Decoded: the decoder.
//   - error: that the ref is unknown.
func (c *countingOpener) Open(_ context.Context, item *queue.Item) (*decode.Decoded, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	frames, ok := c.frames[item.Ref]
	if !ok {
		return nil, errMissing
	}

	c.opened++

	return &decode.Decoded{
		Stream:   &frameStream{opener: c, frames: frames, pos: 0},
		Format:   beep.Format{SampleRate: jobRate, NumChannels: 2, Precision: 2},
		Frames:   frames,
		Seekable: !c.remote[item.Ref],
	}, nil
}

// OpenAt opens nothing partway through.
//
// Returns:
//   - *decode.Decoded: nil.
//   - time.Duration: 0.
//   - error: [audio.ErrNotSeekable].
func (*countingOpener) OpenAt(context.Context, *queue.Item, time.Duration) (*decode.Decoded, time.Duration, error) {
	return nil, 0, audio.ErrNotSeekable
}

// CanOpenAt reports that the fake opens nothing partway through.
//
// Returns:
//   - bool: false.
func (*countingOpener) CanOpenAt(*queue.Item) bool { return false }

// counts returns how many tracks were opened and closed.
//
// Returns:
//   - int: how many were opened.
//   - int: how many were closed.
func (c *countingOpener) counts() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.opened, c.closed
}

// Stream yields nothing, since the jobs never read the frames.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func (*frameStream) Stream([][2]float64) (int, bool) { return 0, false }

// Err reports no failure.
//
// Returns:
//   - error: always nil.
func (*frameStream) Err() error { return nil }

// Len returns the track length in frames.
//
// Returns:
//   - int: the length in frames.
func (s *frameStream) Len() int { return s.frames }

// Position returns the read position in frames.
//
// Returns:
//   - int: the frame index.
func (s *frameStream) Position() int { return s.pos }

// Seek moves the read position to frame p.
//
// Parameters:
//   - p: the frame to move to.
//
// Returns:
//   - error: always nil.
func (s *frameStream) Seek(p int) error {
	s.pos = p

	return nil
}

// Close counts the close on the opener that produced the stream.
//
// Returns:
//   - error: always nil.
func (s *frameStream) Close() error {
	s.opener.mu.Lock()
	defer s.opener.mu.Unlock()

	s.opener.closed++

	return nil
}

// Seek fails.
//
// Returns:
//   - error: always the failure.
func (f *failingSeek) Seek(int) error { return errSeek }

// Open returns a seekable stream whose seeks fail.
//
// Parameters:
//   - ctx: bounds the open.
//   - item: the item to open.
//
// Returns:
//   - *decode.Decoded: the decoder.
//   - error: the open failure.
func (s *seekFailOpener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	dec, err := s.countingOpener.Open(ctx, item)
	if err != nil {
		return nil, err
	}

	stream, ok := dec.Stream.(*frameStream)
	if !ok {
		return nil, errMissing
	}

	dec.Stream = &failingSeek{frameStream: stream}

	return dec, nil
}

// CanOpenAt reports that every item reopens.
//
// Returns:
//   - bool: always true.
func (*panicReopener) CanOpenAt(*queue.Item) bool { return true }

// OpenAt panics.
//
// Returns:
//   - *decode.Decoded: never.
//   - [time.Duration]: never.
//   - error: never.
func (*panicReopener) OpenAt(context.Context, *queue.Item, time.Duration) (*decode.Decoded, time.Duration, error) {
	panic("negative chunk size")
}

// TestOpenJobOffsets covers where an open starts:
//   - at its offset.
//   - from its start for a stream that cannot seek.
//   - opened again from its start when its seek fails partway.
//
// It also covers a real open failure reported as a PlayError, and a decoder that cannot seek
// refusing to move.
func TestOpenJobOffsets(t *testing.T) {
	t.Parallel()

	entry := queue.Entry{Item: queue.Item{Source: "test", Ref: "a", Title: "Angel"}, ID: 3}

	// tests lists each opener with where the decoder starts and how many opens it takes.
	tests := []struct {
		opener func(fake *countingOpener) ItemOpener
		name   string
		start  time.Duration
		opens  int
	}{
		{name: "seekable", opener: func(fake *countingOpener) ItemOpener { return fake }, start: 2 * time.Second, opens: 1},
		{
			name: "cannot seek",
			opener: func(fake *countingOpener) ItemOpener {
				fake.remote = map[string]bool{"a": true}

				return fake
			},
			opens: 1,
		},
		{
			name:   "seek fails",
			opener: func(fake *countingOpener) ItemOpener { return &seekFailOpener{countingOpener: fake} },
			opens:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &countingOpener{frames: map[string]int{"a": 5000}}
			job := openJob{opener: tt.opener(fake), entry: entry, offset: 2 * time.Second}

			dec, start, err := job.run(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.start, start)
			require.NoError(t, dec.Stream.Close())

			opened, closed := fake.counts()
			assert.Equal(t, tt.opens, opened)
			assert.Equal(t, opened, closed, "the decoder whose seek failed is closed")
		})
	}

	job := openJob{opener: &countingOpener{}, entry: entry, offset: 0}

	_, _, err := job.run(t.Context())
	require.ErrorIs(t, err, errMissing)

	var failure *queue.PlayError
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, "Angel", failure.Title)

	dec := &decode.Decoded{
		Stream: &frameStream{opener: &countingOpener{}, frames: 10, pos: 0},
		Format: beep.Format{SampleRate: jobRate, NumChannels: 2, Precision: 2},
		Frames: 10,
	}
	require.ErrorIs(t, seekDecoded(dec, 0), audio.ErrNotSeekable)
}

// TestReopenGuarded covers a seek whose open panics. The panic becomes the failure of the seek.
func TestReopenGuarded(t *testing.T) {
	t.Parallel()

	item := queue.Item{Source: "local", Ref: "a"}

	dec, start, err := reopenGuarded(t.Context(), &panicReopener{}, &item, time.Second)
	require.ErrorIs(t, err, errPanic)
	assert.Nil(t, dec)
	assert.Zero(t, start)
}

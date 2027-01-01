// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// seekRate is the sample rate of the test WAV streams, one frame per millisecond.
const seekRate = 1000

// Test redial failures.
var (
	// errStationGone is what a test redial fails with.
	errStationGone = errors.New("station gone")
	// errEventEnded is what a redial of a finished event fails with.
	errEventEnded = errors.New("event ended")
)

// seekingSource serves 8-bit mono WAV streams whose samples count up from where they start. It
// opens them partway through from a chosen point before the offset.
type seekingSource struct {
	// lead is how far before the offset the stream starts.
	lead time.Duration
	// length is the track's length.
	length time.Duration
}

// plainSource opens streams but cannot open them partway through.
type plainSource struct{}

// primedBody is a stream body that records being primed.
type primedBody struct {
	io.ReadCloser

	// primed counts the calls to Prime.
	primed *atomic.Int32
}

// liveSource serves a live stream whose first connection holds firstFrames frames and whose redials
// hand out the bodies the test queues, or fail once the queue is empty.
type liveSource struct {
	// redials receives the body of each new connection.
	redials chan []byte
	// first is the first connection's body.
	first []byte
	// feed is the stream's feed, or nil.
	feed *audio.LiveFeed
}

// eventSource serves a live stream, such as an HLS event, whose first connection drops and redials
// to a second one, which ends the stream when it ends. Another redial by the first connection's
// rule would play the event again from its start.
type eventSource struct {
	// dials counts the redials by the first connection's rule.
	dials atomic.Int32
}

// wavFrom returns a WAV file of 8-bit mono samples at 1,000 Hz, one frame per millisecond. The
// sample of each frame is one more than the last, starting at the first value passed in.
//
// Parameters:
//   - from: the value of the first sample.
//   - frames: how many frames the file has.
//
// Returns:
//   - []byte: the file.
func wavFrom(from, frames int) []byte {
	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(36+frames))
	out.WriteString("WAVEfmt ")

	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(seekRate), uint32(seekRate), uint16(1), uint16(8)} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}

	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(frames))

	for i := range frames {
		out.WriteByte(byte((from + i) % 256))
	}

	return out.Bytes()
}

// sample is the value that an 8-bit sample of a WAV file decodes to.
//
// Parameters:
//   - value: the sample, of which only the low 8 bits count.
//
// Returns:
//   - float64: the value, from -1 to 1.
func sample(value int) float64 {
	return float64(value%256)/(1<<8)*2 - 1
}

// Open serves the stream from its start.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (s *seekingSource) Open(context.Context, string) (*audio.Stream, error) {
	frames := int(s.length / time.Millisecond)

	return &audio.Stream{Body: io.NopCloser(bytes.NewReader(wavFrom(0, frames))), Codec: audio.CodecWAV}, nil
}

// OpenAt serves the stream from lead before offset.
//
// Parameters:
//   - offset: the position to open at.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (s *seekingSource) OpenAt(_ context.Context, _ string, offset time.Duration) (*audio.Stream, error) {
	start := offset - s.lead
	from := int(start / time.Millisecond)
	frames := int(s.length/time.Millisecond) - from

	return &audio.Stream{
		Body: io.NopCloser(bytes.NewReader(wavFrom(from, frames))), Codec: audio.CodecWAV, Start: start, Length: s.length,
	}, nil
}

// Open serves a short stream.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (plainSource) Open(context.Context, string) (*audio.Stream, error) {
	return &audio.Stream{Body: io.NopCloser(bytes.NewReader(wavFrom(0, 10))), Codec: audio.CodecWAV}, nil
}

// Prime records the call.
//
// Returns:
//   - error: always nil.
func (b *primedBody) Prime(context.Context, int) error {
	b.primed.Add(1)

	return nil
}

// Open serves the first connection, which redials when it ends.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (l *liveSource) Open(context.Context, string) (*audio.Stream, error) {
	return &audio.Stream{
		Body: io.NopCloser(bytes.NewReader(l.first)), Codec: audio.CodecWAV, Redial: l.redial, Live: l.feed,
	}, nil
}

// redial hands out the next queued connection.
//
// Returns:
//   - *audio.Stream: the connection.
//   - error: that the station is gone.
func (l *liveSource) redial(context.Context) (*audio.Stream, error) {
	select {
	case body := <-l.redials:
		return &audio.Stream{Body: io.NopCloser(bytes.NewReader(body)), Codec: audio.CodecWAV, Redial: l.redial}, nil
	default:
		return nil, errStationGone
	}
}

// Open serves the first connection, which redials to the second.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (e *eventSource) Open(context.Context, string) (*audio.Stream, error) {
	return &audio.Stream{Body: io.NopCloser(bytes.NewReader(wavFrom(0, 50))), Codec: audio.CodecWAV, Redial: e.again}, nil
}

// again serves the second connection, whose own redial ends the stream.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (e *eventSource) again(context.Context) (*audio.Stream, error) {
	e.dials.Add(1)

	ended := func(context.Context) (*audio.Stream, error) { return nil, errEventEnded }

	return &audio.Stream{Body: io.NopCloser(bytes.NewReader(wavFrom(100, 50))), Codec: audio.CodecWAV, Redial: ended}, nil
}

// TestOpenerOpenAt covers opening partway through. A stream that starts before the offset is
// decoded up to it, so it starts at the offset exactly, and its length is the track's. An offset of
// zero opens the track from its start. Each decoder has the revision of its source.
func TestOpenerOpenAt(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	server := &seekingSource{lead: 300 * time.Millisecond, length: 3 * time.Second}
	reg.Register("server", source.Player{Open: server, Seek: server, Revision: 2})

	item := &queue.Item{Source: "server", Ref: "song"}
	require.True(t, New(reg, nil, nil).CanOpenAt(item))

	dec, start, err := New(reg, nil, nil).OpenAt(t.Context(), item, 1500*time.Millisecond)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.Equal(t, 1500*time.Millisecond, start)
	assert.Equal(t, 3000, dec.Frames, "the length is the track's")
	assert.Equal(t, int64(2), dec.Revision)

	out := make([][2]float64, 1)
	n, ok := dec.Stream.Stream(out)
	require.True(t, ok)
	require.Equal(t, 1, n)
	assert.InDelta(t, sample(1500), out[0][0], 1e-9)

	whole, start, err := New(reg, nil, nil).OpenAt(t.Context(), item, 0)
	require.NoError(t, err)

	t.Cleanup(func() { _ = whole.Stream.Close() })

	assert.Zero(t, start)
	assert.Equal(t, 3000, whole.Frames)
	assert.Equal(t, int64(2), whole.Revision)
}

// TestOpenerOpenAtBetweenFrames covers an offset between two frames, at which the stream starts
// itself rather than a fraction of a frame short, so a caller that compares the two finds them
// equal.
func TestOpenerOpenAtBetweenFrames(t *testing.T) {
	t.Parallel()

	// The stream starts on a frame, such as at a cue point, and the offset falls 0.4 ms past one.
	lead := 300*time.Millisecond + 400*time.Microsecond
	reg := source.NewRegistry()
	server := &seekingSource{lead: lead, length: 3 * time.Second}
	reg.Register("server", source.Player{Open: server, Seek: server})

	offset := 1500*time.Millisecond + 400*time.Microsecond

	dec, start, err := New(reg, nil, nil).OpenAt(t.Context(), &queue.Item{Source: "server", Ref: "song"}, offset)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.Equal(t, offset, start)
}

// TestOpenerOpenAtPrimes covers the read-ahead of a reopened stream being filled before the
// decoder is handed back.
func TestOpenerOpenAtPrimes(t *testing.T) {
	t.Parallel()

	primed := &atomic.Int32{}
	reg := source.NewRegistry()
	server := primingSource{primed: primed}
	reg.Register("server", source.Player{Open: server, Seek: server})

	dec, _, err := New(reg, nil, nil).OpenAt(t.Context(), &queue.Item{Source: "server", Ref: "song"}, time.Second)
	require.NoError(t, err)

	t.Cleanup(func() { _ = dec.Stream.Close() })

	assert.Equal(t, int32(1), primed.Load())
}

// primingSource serves a reopened stream whose body records being primed.
type primingSource struct {
	// primed counts the calls to Prime.
	primed *atomic.Int32
}

// Open serves a short stream.
//
// Parameters:
//   - ctx: bounds the open.
//   - ref: the item's ref.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (p primingSource) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	return plainSource{}.Open(ctx, ref)
}

// OpenAt serves a stream that starts at offset.
//
// Parameters:
//   - offset: the position to open at.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (p primingSource) OpenAt(_ context.Context, _ string, offset time.Duration) (*audio.Stream, error) {
	body := &primedBody{ReadCloser: io.NopCloser(bytes.NewReader(wavFrom(0, 100))), primed: p.primed}

	return &audio.Stream{Body: body, Codec: audio.CodecWAV, Start: offset}, nil
}

// TestOpenerOpenAtRefuses covers items that cannot open partway through, which come from a source
// that is not a seeker or from an unknown one.
func TestOpenerOpenAtRefuses(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	reg.Register("plain", source.Player{Open: plainSource{}})

	plain := &queue.Item{Source: "plain", Ref: "x"}
	assert.False(t, New(reg, nil, nil).CanOpenAt(plain))

	_, _, err := New(reg, nil, nil).OpenAt(t.Context(), plain, time.Second)
	require.ErrorIs(t, err, audio.ErrNotSeekable)

	unknown := &queue.Item{Source: "nowhere", Ref: "x"}
	assert.False(t, New(reg, nil, nil).CanOpenAt(unknown))

	_, _, err = New(reg, nil, nil).OpenAt(t.Context(), unknown, time.Second)
	require.EqualError(t, err, "unknown source: \"nowhere\"")
}

// TestOpenerOpenLive covers a live stream. It plays its first connection and then plays the next
// one after it redials. It ends with the redial's error once the source gives up.
func TestOpenerOpenLive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := &liveSource{redials: make(chan []byte, 1), first: wavFrom(0, 50)}
		src.redials <- wavFrom(100, 50)

		reg := source.NewRegistry()
		reg.Register("radio", source.Player{Open: src})

		dec, err := New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "radio", Ref: "station"})
		require.NoError(t, err)

		synctest.Wait()

		out := make([][2]float64, 100)
		n, ok := dec.Stream.Stream(out)
		require.True(t, ok)
		require.Equal(t, 100, n)
		assert.InDelta(t, sample(10), out[10][0], 1e-9, "the first connection plays, past its 10 ms fade-in")
		assert.InDelta(t, sample(100), out[50][0], 1e-9, "then the redialed one")

		n, ok = dec.Stream.Stream(out)
		assert.Zero(t, n)
		assert.False(t, ok)
		require.ErrorIs(t, dec.Stream.Err(), errStationGone)
		require.NoError(t, dec.Stream.Close())
	})
}

// TestOpenerOpenLiveRedialsByLatest covers a live stream whose connections each say how to
// redial. When the second connection ends, its own rule applies. A finished event then ends
// rather than playing again from its start.
func TestOpenerOpenLiveRedialsByLatest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := &eventSource{}

		reg := source.NewRegistry()
		reg.Register("radio", source.Player{Open: src})

		dec, err := New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "radio", Ref: "event"})
		require.NoError(t, err)

		synctest.Wait()

		out := make([][2]float64, 100)
		n, ok := dec.Stream.Stream(out)
		require.True(t, ok)
		require.Equal(t, 100, n)
		assert.InDelta(t, sample(100), out[50][0], 1e-9, "the second connection plays")

		n, ok = dec.Stream.Stream(out)
		assert.Zero(t, n)
		assert.False(t, ok)
		require.ErrorIs(t, dec.Stream.Err(), errEventEnded)
		assert.Equal(t, int32(1), src.dials.Load())
		require.NoError(t, dec.Stream.Close())
	})
}

// TestOpenerOpenLiveRedialsUndecodable covers a redial whose new connection starts with bytes no
// decoder takes, which is dropped for another one that plays. A stream whose connections never
// decode ends after a few tries.
func TestOpenerOpenLiveRedialsUndecodable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := &liveSource{redials: make(chan []byte, 2), first: wavFrom(0, 50)}
		src.redials <- []byte("not audio")
		src.redials <- wavFrom(100, 50)

		reg := source.NewRegistry()
		reg.Register("radio", source.Player{Open: src})

		dec, err := New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "radio", Ref: "station"})
		require.NoError(t, err)

		synctest.Wait()

		out := make([][2]float64, 100)
		n, ok := dec.Stream.Stream(out)
		require.True(t, ok)
		require.Equal(t, 100, n)
		assert.InDelta(t, sample(100), out[50][0], 1e-9, "the connection after the undecodable one plays")
		require.NoError(t, dec.Stream.Close())
	})

	var garbled func(context.Context) (*audio.Stream, error)

	garbled = func(context.Context) (*audio.Stream, error) {
		return &audio.Stream{
			Body: io.NopCloser(bytes.NewReader([]byte("not audio"))), Codec: audio.CodecWAV, Redial: garbled,
		}, nil
	}

	broken := &redialer{redial: garbled, external: nil}

	_, err := broken.Redial(t.Context())
	require.Error(t, err, "a stream that never decodes ends")
}

// TestRedialerLastConnection covers a connection that says it cannot be redialed, which plays until
// its stream ends.
func TestRedialerLastConnection(t *testing.T) {
	t.Parallel()

	last := &redialer{redial: func(context.Context) (*audio.Stream, error) {
		return &audio.Stream{Body: io.NopCloser(bytes.NewReader(wavFrom(0, 50))), Codec: audio.CodecWAV}, nil
	}, external: nil}

	feed, err := last.Redial(t.Context())
	require.NoError(t, err)
	require.NoError(t, feed.Stop.Close())

	_, err = last.Redial(t.Context())
	require.ErrorIs(t, err, errLastConnection)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// Errors the fake sources return.
var (
	// errOffline is the error failingSource returns.
	errOffline = errors.New("offline")
	// errHungUp is the error a stalled body's read returns once the body is closed.
	errHungUp = errors.New("hung up")
)

// failingSource is a source whose every Open fails, like a remote server that is down.
type failingSource struct{}

// stallingBody sends the first bytes of a file and then waits as a server that stops sending does,
// until it is closed.
type stallingBody struct {
	// data is what the server sends before it stalls.
	data *bytes.Reader
	// closed is closed by Close, which ends a read that waits.
	closed chan struct{}
	// once makes Close safe to call twice.
	once sync.Once
}

// stallingSource streams its one body from a server.
type stallingSource struct {
	// body is the body every open streams.
	body *stallingBody
}

// Open always fails as offline.
//
// Returns:
//   - *audio.Stream: always nil.
//   - error: always the failure.
func (failingSource) Open(context.Context, string) (*audio.Stream, error) {
	return nil, errOffline
}

// Read sends what is left of the data and then waits until the body is closed.
//
// Parameters:
//   - dst: the buffer.
//
// Returns:
//   - int: how many bytes were read.
//   - error: that the body closed.
func (b *stallingBody) Read(dst []byte) (int, error) {
	if b.data.Len() > 0 {
		return b.data.Read(dst)
	}

	<-b.closed

	return 0, errHungUp
}

// Close ends a read that waits.
//
// Returns:
//   - error: always nil.
func (b *stallingBody) Close() error {
	b.once.Do(func() { close(b.closed) })

	return nil
}

// Open streams the body through a read-ahead.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: always nil.
func (s stallingSource) Open(context.Context, string) (*audio.Stream, error) {
	return &audio.Stream{
		Body: readahead.New(s.body, 0), Redial: nil, Live: nil, Path: "", Codec: audio.CodecWAV, Start: 0, Length: 0,
	}, nil
}

// fixture returns the absolute path of a file in the audio package's testdata.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - string: the path.
func fixture(t *testing.T, name string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join("..", "..", "audio", "testdata", name))
	require.NoError(t, err)

	return path
}

// TestOpenerOpen covers resolving an item to its registered source and decoding it. It also covers
// the errors for an unknown source, a failing source, data that does not decode, and an unsupported
// codec.
func TestOpenerOpen(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	reg.Register(source.LocalKey, source.Player{Open: &local.Source{}})
	reg.Register("remote", source.Player{Open: failingSource{}})

	t.Run("decodes a local file", func(t *testing.T) {
		t.Parallel()

		dec, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "s16-44k-stereo.flac")))))
		require.NoError(t, err)

		defer dec.Stream.Close()

		assert.EqualValues(t, 44100, dec.Format.SampleRate, "the FLAC fixture decodes at its own rate")
		assert.True(t, dec.Seekable)
	})

	t.Run("unknown source", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "nowhere", Ref: "x"})
		require.EqualError(t, err, "unknown source: \"nowhere\"")
	})

	t.Run("source error", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
		require.ErrorIs(t, err, errOffline)
	})

	t.Run("decode error", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "not-audio.mp3")))))
		require.Error(t, err)
	})

	t.Run("unsupported codec", func(t *testing.T) {
		t.Parallel()

		_, err := open.New(reg, nil, nil).Open(t.Context(), new(queue.ItemOf(local.FileTrack(fixture(t, "generate.sh")))))
		require.ErrorIs(t, err, decode.ErrUnsupportedCodec)
	})
}

// TestOpenerRegisterWhileOpening covers a source registering while items open, under the race
// detector. The new source opens once it is registered.
func TestOpenerRegisterWhileOpening(t *testing.T) {
	t.Parallel()

	reg := source.NewRegistry()
	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 100 {
			_, _ = open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
		}
	}()

	for range 100 {
		reg.Register("remote", source.Player{Open: failingSource{}})
	}

	<-done

	_, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "x"})
	require.ErrorIs(t, err, errOffline)
}

// TestOpenerOpenFFmpeg covers a format only ffmpeg decodes opening through ffmpeg once the registry
// has it, and failing with a clear error before.
func TestOpenerOpenFFmpeg(t *testing.T) {
	t.Parallel()

	item := queue.ItemOf(local.FileTrack(fixture(t, "aac-44k.m4a")))

	registry := source.NewRegistry()
	registry.Register(source.LocalKey, source.Player{Open: &local.Source{}})

	_, err := open.New(registry, nil, nil).Open(t.Context(), &item)
	require.ErrorIs(t, err, decode.ErrNeedsFFmpeg)

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	decoded, err := open.New(registry, ff, nil).Open(t.Context(), &item)
	require.NoError(t, err)
	assert.True(t, decoded.Seekable)
	require.NoError(t, decoded.Stream.Close())
}

// TestOpenerRemoteStallPlaysSilence covers a remote track whose server stops sending partway
// through, with the device pulling frames on a goroutine of its own.
//
// The device plays the audio that arrived, then silence, and never waits on the network. A stop
// flushes the sink within a device period instead of waiting for the server.
func TestOpenerRemoteStallPlaysSilence(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(fixture(t, "s16-44k.wav"))
	require.NoError(t, err)

	// About 340 ms of the 500 ms tone arrive before the server stalls.
	body := &stallingBody{data: bytes.NewReader(data[:60_000]), closed: make(chan struct{}), once: sync.Once{}}
	t.Cleanup(func() { _ = body.Close() })

	reg := source.NewRegistry()
	reg.Register("remote", source.Player{Open: stallingSource{body: body}})

	dec, err := open.New(reg, nil, nil).Open(t.Context(), &queue.Item{Source: "remote", Ref: "song"})
	require.NoError(t, err)

	eng, sink := audiotest.OpenEngine(t, output.DefaultSampleRate, 441)
	track := engine.NewTrack(dec, 1)

	sink.Flush(func() { eng.Load(track, 0) })
	sink.Play()

	var (
		silent atomic.Bool
		device sync.WaitGroup
	)

	stop := make(chan struct{})

	// The device pulls 10 ms at a time, ten times faster than it plays, as long as it can.
	device.Go(func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
			}

			silent.Store(isSilent(sink.Advance(441)))
		}
	})

	t.Cleanup(func() {
		// Ending the stall lets a device that waits on it go on, so it can stop.
		_ = body.Close()

		close(stop)
		device.Wait()

		sink.Flush(func() { eng.Load(nil, 0) })

		for _, done := range eng.TakeFinished() {
			_ = done.Track.Close()
		}
	})

	require.Eventually(t, silent.Load, 2*time.Second, 5*time.Millisecond,
		"the device plays silence while the server sends nothing")

	flushed := make(chan struct{})

	go func() {
		defer close(flushed)

		sink.Flush(func() { eng.Load(nil, 0) })
	}()

	select {
	case <-flushed:
	case <-time.After(250 * time.Millisecond):
		require.Fail(t, "a stop waits on the stalled server")
	}
}

// isSilent reports whether every frame is silence. No frames are not silence, since the device
// pulled nothing.
//
// Parameters:
//   - frames: the frames.
//
// Returns:
//   - bool: whether they are silent.
func isSilent(frames [][2]float64) bool {
	if len(frames) == 0 {
		return false
	}

	for _, frame := range frames {
		if frame != [2]float64{} {
			return false
		}
	}

	return true
}

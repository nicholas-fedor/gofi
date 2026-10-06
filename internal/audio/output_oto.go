// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux || cgo

package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

var _ Sink = (*otoSink)(nil)

// otoSink is a [Sink] backed by an oto context and a single oto player.
type otoSink struct {
	ctx    *oto.Context
	player *oto.Player
	reader *pcmReader
	rate   int
	mu     sync.Mutex
}

// Open opens the audio device and returns a paused sink that pulls frames from src.
//
// The device can be opened only once per process. A sink that fails later must be replaced by
// restarting gofi.
//
// Params:
//   - ctx: bounds the wait for the device to become ready.
//   - opts: output configuration.
//   - src: the frame source, called from the device read goroutine.
//
// Returns:
//   - The opened sink, or an error if the device is unavailable.
func Open(ctx context.Context, opts Options, src FrameSource) (Sink, error) {
	rate := opts.sampleRate()

	otoCtx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:      rate,
		ChannelCount:    channels,
		Format:          oto.FormatFloat32LE,
		BufferSize:      opts.DeviceBuffer,
		ApplicationName: opts.AppName,
	})
	if err != nil {
		return nil, fmt.Errorf("open audio device: %w", err)
	}

	select {
	case <-ready:
	case <-ctx.Done():
		return nil, fmt.Errorf("open audio device: %w", ctx.Err())
	}

	err = otoCtx.Err()
	if err != nil {
		return nil, fmt.Errorf("open audio device: %w", err)
	}

	reader := newPCMReader(src)
	player := otoCtx.NewPlayer(reader)

	if opts.StreamBuffer > 0 {
		frames := int(int64(rate) * int64(opts.StreamBuffer) / int64(time.Second))
		player.SetBufferSize(frames * bytesPerFrame)
	}

	return &otoSink{ctx: otoCtx, player: player, reader: reader, rate: rate}, nil
}

// Play starts or resumes output.
func (s *otoSink) Play() {
	s.player.Play()
}

// Pause stops output immediately.
func (s *otoSink) Pause() {
	s.player.Pause()
}

// SetVolume sets the output gain.
func (s *otoSink) SetVolume(volume float64) {
	s.player.SetVolume(volume)
}

// Flush discards buffered frames and runs fn while no read is in flight.
func (s *otoSink) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reader.onFlush = fn

	// The player clears its buffer, waits for any in-flight Read, then calls reader.Seek, which
	// runs fn. The reader always implements io.Seeker, so Seek cannot fail.
	_, _ = s.player.Seek(0, io.SeekStart)

	s.reader.onFlush = nil
}

// Buffered returns the frames read from the source but not yet sent to the device.
func (s *otoSink) Buffered() int {
	return s.player.BufferedSize() / bytesPerFrame
}

// SampleRate returns the output sample rate.
func (s *otoSink) SampleRate() int {
	return s.rate
}

// Err returns a fatal device or stream error, if any.
func (s *otoSink) Err() error {
	err := errors.Join(s.ctx.Err(), s.player.Err())
	if err != nil {
		return fmt.Errorf("audio output: %w", err)
	}

	return nil
}

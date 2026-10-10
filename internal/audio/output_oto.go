// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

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

// Output is the [Sink] for the audio device, backed by an oto context and one oto player.
type Output struct {
	ctx    *oto.Context
	player *oto.Player
	reader *pcmReader
	rate   int
	mu     sync.Mutex
}

var _ Sink = (*Output)(nil)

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
func Open(ctx context.Context, opts Options, src FrameSource) (*Output, error) {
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

	return &Output{ctx: otoCtx, player: player, reader: reader, rate: rate, mu: sync.Mutex{}}, nil
}

// Buffered returns the frames read from the source but not yet sent to the device.
func (s *Output) Buffered() int {
	return s.player.BufferedSize() / bytesPerFrame
}

// Device returns what the output plays through: its sample rate and format. oto picks its
// backend on its own, such as PulseAudio with ALSA as the fallback on Linux, and does not say
// which one it opened, so the backend stays unknown.
//
// Returns:
//   - Device: the device, with no backend.
func (s *Output) Device() Device {
	return Device{Backend: "", Format: sampleFormat, SampleRate: s.rate}
}

// Err returns a fatal device or stream error, if any, which wraps [ErrDevice].
func (s *Output) Err() error {
	err := errors.Join(s.ctx.Err(), s.player.Err())
	if err != nil {
		return fmt.Errorf("audio output: %w: %w", ErrDevice, err)
	}

	return nil
}

// Flush discards buffered frames and runs fn while no read is in flight.
func (s *Output) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reader.onFlush = fn

	// The player clears its buffer, waits for any in-flight Read, then calls reader.Seek, which
	// runs fn. The reader always implements io.Seeker, so Seek cannot fail.
	_, _ = s.player.Seek(0, io.SeekStart) //nolint:errcheck // pcmReader.Seek never fails.

	s.reader.onFlush = nil
}

// Pause stops output immediately.
func (s *Output) Pause() {
	s.player.Pause()
}

// Play starts or resumes output.
func (s *Output) Play() {
	s.player.Play()
}

// SampleRate returns the output sample rate.
func (s *Output) SampleRate() int {
	return s.rate
}

// SetVolume sets the output gain.
func (s *Output) SetVolume(volume float64) {
	s.player.SetVolume(volume)
}

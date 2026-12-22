// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/ebitengine/oto/v3"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Fixed is the [Sink] for the audio device, backed by an oto context and one oto player.
type Fixed struct {
	ctx    *oto.Context
	player *oto.Player
	reader *pcmReader
	rate   int
	mu     sync.Mutex
}

var _ Sink = (*Fixed)(nil)

// Open opens the audio device and returns a paused sink that pulls frames from a frame source.
//
// The device can be opened only once per process. A sink that fails later must be replaced by
// restarting gofi.
//
// Parameters:
//   - ctx: bounds the wait for the device to become ready.
//   - opts: output configuration.
//   - src: the frame source, called from the device read goroutine.
//
// Returns:
//   - *Fixed: the opened sink.
//   - error: the context's end, or why the device is unavailable.
func Open(ctx context.Context, opts Options, src FrameSource) (*Fixed, error) {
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
		player.SetBufferSize(audio.FrameCount(opts.StreamBuffer, rate) * bytesPerFrame)
	}

	return &Fixed{ctx: otoCtx, player: player, reader: reader, rate: rate, mu: sync.Mutex{}}, nil
}

// Buffered returns the frames read from the source but not yet sent to the device.
//
// Returns:
//   - int: the number of frames.
func (s *Fixed) Buffered() int {
	return s.player.BufferedSize() / bytesPerFrame
}

// Device returns the sample rate and format the output plays at. oto picks its backend on its own,
// such as PulseAudio with ALSA as the fallback on Linux. Since it does not say which one it opened,
// the backend is empty.
//
// Returns:
//   - Device: the device, with no backend.
func (s *Fixed) Device() Device {
	return Device{Backend: "", Format: sampleFormat, SampleRate: s.rate}
}

// Err returns a fatal device or stream error, if any, which wraps [ErrDevice].
//
// Returns:
//   - error: the failure, or nil while the device works.
func (s *Fixed) Err() error {
	err := errors.Join(s.ctx.Err(), s.player.Err())
	if err != nil {
		return fmt.Errorf("audio output: %w: %w", ErrDevice, err)
	}

	return nil
}

// Flush discards buffered frames and runs a function while no read is in flight.
//
// Parameters:
//   - fn: the function to run.
func (s *Fixed) Flush(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reader.onFlush = fn

	// The player clears its buffer and waits for any in-flight Read. Then it calls reader.Seek,
	// which runs the function. The reader always implements io.Seeker, so Seek cannot fail.
	_, _ = s.player.Seek(0, io.SeekStart) //nolint:errcheck // pcmReader.Seek never fails.

	s.reader.onFlush = nil
}

// Pause stops output at once.
func (s *Fixed) Pause() {
	s.player.Pause()
}

// Play starts or resumes output.
func (s *Fixed) Play() {
	s.player.Play()
}

// SampleRate returns the output sample rate.
//
// Returns:
//   - int: the rate in Hz.
func (s *Fixed) SampleRate() int {
	return s.rate
}

// SetVolume sets the output gain.
//
// Parameters:
//   - volume: the gain from 0 to 1.
func (s *Fixed) SetVolume(volume float64) {
	s.player.SetVolume(volume)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// RateReader reads the sample rate setting the audio device opens at, as the settings do.
type RateReader interface {
	// SampleRate returns the output sample rate setting in Hz, or 0 for auto.
	SampleRate(ctx context.Context) (int, error)
}

// DecodingOpener opens the queue's items, decoding through ffmpeg once it is given, as the
// source registry does.
type DecodingOpener interface {
	Opener

	// UseFFmpeg decodes the formats with no native decoder through ff.
	UseFFmpeg(ff *audio.FFmpeg)
}

// DeviceOptions configure [OpenDevice].
type DeviceOptions struct {
	// Settings hold the audio.sample_rate setting the device opens at.
	Settings RateReader
	// Sources open the items the controller plays, and take the ffmpeg decoder when ffmpeg is
	// installed.
	Sources DecodingOpener
	// Resumer says where items resume, such as the podcasts' episodes, or is nil.
	Resumer Resumer
	// AppName is the name the OS audio mixer shows for the output.
	AppName string
	// Gain is the ReplayGain the first track plays at from its first frame, before the watch of
	// the settings starts.
	Gain GainSettings
}

// Devices are what the controller plays through: the ffmpeg decoder and the audio output.
type Devices struct {
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed.
	FFmpeg *audio.FFmpeg
	// Output is what the audio output plays through.
	Output audio.Device
}

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// OpenDevice opens the audio device at the configured sample rate and builds the controller on
// it, playing from the options' sources with their ReplayGain. A rate of auto plays each track at
// its own rate where the sound server lets gofi change the rate, and at the default rate
// elsewhere. ffmpeg decodes straight to the rate a track plays at, so nothing needs resampling
// after it. Without it, the formats only ffmpeg reads fail to open, and gofi doctor says why.
//
// Parameters:
//   - ctx: cancellation for the settings read and the device open, and the lifetime of an output
//     that follows the tracks' rates.
//   - opts: the settings, the sources, the resumer and the first track's gain.
//
// Returns:
//   - *Controller: the controller, not yet running.
//   - Devices: the ffmpeg decoder, nil when ffmpeg is not installed, and what the audio output
//     plays through.
//   - error: the settings or audio device failure.
func OpenDevice(ctx context.Context, opts *DeviceOptions) (*Controller, Devices, error) {
	rate, err := opts.Settings.SampleRate(ctx)
	if err != nil {
		return nil, Devices{}, fmt.Errorf("read sample rate: %w", err)
	}

	engine, sink, err := openOutput(ctx, opts.AppName, rate)
	if err != nil {
		return nil, Devices{}, fmt.Errorf("%w (run gofi doctor)", err)
	}

	// An output that follows the tracks' rates has ffmpeg decode each file at its own rate.
	ffRate := sink.SampleRate()
	if rate <= 0 && engine.Follows() {
		ffRate = 0
	}

	ff, err := audio.FindFFmpeg(ctx, ffRate)
	if err == nil {
		opts.Sources.UseFFmpeg(ff)
	}

	ctrl := New(sink, engine, opts.Sources, Options{Rand: nil, Tick: 0, Gain: opts.Gain, Resumer: opts.Resumer})

	return ctrl, Devices{FFmpeg: ff, Output: sink.Device()}, nil
}

// openOutput opens the audio output and the engine that feeds it: for auto, an output that
// follows each track's rate, where the sound server offers one, or else an output at one rate.
//
// Parameters:
//   - ctx: cancellation for the device open, and the lifetime of an output that follows the
//     tracks' rates.
//   - name: the name the OS audio mixer shows for the output.
//   - rate: the output rate in Hz, or 0 for auto.
//
// Returns:
//   - *audio.Engine: the engine.
//   - audio.DeviceSink: the output.
//   - error: the audio device failure.
//
//nolint:ireturn // The output that follows the tracks' rates and the one at one rate share the interface.
func openOutput(ctx context.Context, name string, rate int) (*audio.Engine, audio.DeviceSink, error) {
	opts := audio.Options{AppName: name, SampleRate: rate, DeviceBuffer: 0, StreamBuffer: streamBuffer}

	if rate <= 0 {
		opts.SampleRate = audio.DefaultSampleRate

		engine := audio.NewFollowingEngine(opts.SampleRate)

		// Where no output follows the rates, auto plays at the default rate.
		sink, err := audio.OpenFollowing(ctx, opts, engine)
		if err == nil {
			return engine, sink, nil
		}
	}

	engine := audio.NewEngine(opts.SampleRate)

	sink, err := audio.Open(ctx, opts, engine)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // The output's failure says what failed.
	}

	return engine, sink, nil
}

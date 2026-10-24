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
	// Int returns the value of a whole number setting.
	Int(ctx context.Context, key string) (int, error)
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

const (
	// sampleRateKey is the setting of the rate the audio device opens at.
	sampleRateKey = "audio.sample_rate"
	// streamBuffer is how far the audio output reads ahead of the device.
	streamBuffer = 150 * time.Millisecond
)

// OpenDevice opens the audio device at the configured sample rate and builds the controller on
// it, playing from the options' sources with their ReplayGain. ffmpeg decodes straight to the
// output rate, so nothing needs resampling after it. Without it, the formats only ffmpeg reads
// fail to open, and gofi doctor says why.
//
// Parameters:
//   - ctx: cancellation for the settings read and the device open.
//   - opts: the settings, the sources, the resumer and the first track's gain.
//
// Returns:
//   - *Controller: the controller, not yet running.
//   - Devices: the ffmpeg decoder, nil when ffmpeg is not installed, and what the audio output
//     plays through.
//   - error: the settings or audio device failure.
func OpenDevice(ctx context.Context, opts *DeviceOptions) (*Controller, Devices, error) {
	rate, err := opts.Settings.Int(ctx, sampleRateKey)
	if err != nil {
		return nil, Devices{}, fmt.Errorf("read sample rate: %w", err)
	}

	engine := audio.NewEngine(rate)

	ff, err := audio.FindFFmpeg(ctx, rate)
	if err == nil {
		opts.Sources.UseFFmpeg(ff)
	}

	sink, err := audio.Open(ctx, audio.Options{
		AppName:      opts.AppName,
		SampleRate:   rate,
		DeviceBuffer: 0,
		StreamBuffer: streamBuffer,
	}, engine)
	if err != nil {
		return nil, Devices{}, fmt.Errorf("%w (run gofi doctor)", err)
	}

	ctrl := New(sink, engine, opts.Sources, Options{Rand: nil, Tick: 0, Gain: opts.Gain, Resumer: opts.Resumer})

	return ctrl, Devices{FFmpeg: ff, Output: sink.Device()}, nil
}

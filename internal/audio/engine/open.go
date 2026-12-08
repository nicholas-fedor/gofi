// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// OpenOptions configure [Open].
type OpenOptions struct {
	// Output opens the output in place of the device's, in both of its roles: the output that
	// follows the tracks' rates in auto, and the one at one rate otherwise.
	//
	// The end-to-end tests pass the null output, and other tests a fake sink. Nil plays through the
	// device.
	Output Opener
	// AppName is the name the operating system's audio mixer shows for the output.
	AppName string
	// SampleRate is the rate the output plays at, or 0 for auto. Auto plays each track at its own
	// rate where the sound server lets gofi change the rate.
	SampleRate int
}

// Opener opens an output that plays what a frame source streams, such as [output.OpenNull]
// through [OutputOf].
type Opener func(ctx context.Context, opts output.Options, src output.FrameSource) (output.DeviceSink, error)

// outputs are the two outputs [Open] chooses between.
type outputs struct {
	// following opens an output that follows each track's rate, or fails on a sound server
	// without one.
	following Opener
	// fixed opens an output at one rate.
	fixed Opener
}

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// Open opens the audio output and the engine that feeds it. For auto, it opens an output that
// follows each track's rate where one opens, or else an output at the default rate. For a fixed
// rate, it opens an output at that rate.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - opts: the rate, the name the mixer shows and the output to open in place of the device's.
//
// Returns:
//   - *Engine: the engine, which follows the tracks' rates when its output does.
//   - output.DeviceSink: the output.
//   - error: the device failure.
//
//nolint:ireturn // The output that follows the tracks' rates and the one at one rate share the interface.
func Open(ctx context.Context, opts OpenOptions) (*Engine, output.DeviceSink, error) {
	outs := deviceOutputs()
	if opts.Output != nil {
		outs = outputs{following: opts.Output, fixed: opts.Output}
	}

	return openOutput(ctx, opts.AppName, opts.SampleRate, outs)
}

// DecodeRate returns the rate ffmpeg decodes at for the engine. For an engine that follows the
// tracks' rates, it returns 0, which means each file's own rate, because nothing then needs
// resampling after ffmpeg. Otherwise it returns the one rate the engine plays at.
//
// Returns:
//   - int: the rate in Hz, or 0.
func (e *Engine) DecodeRate() int {
	if e.follow {
		return 0
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	return e.rate
}

// deviceOutputs returns the outputs that play through the audio device: the sound server's
// output that follows the tracks' rates, and oto's at one rate.
//
// Returns:
//   - outputs: the outputs.
func deviceOutputs() outputs {
	return outputs{following: OutputOf(output.OpenFollowing), fixed: OutputOf(output.Open)}
}

// OutputOf turns the constructor of one output into an [Opener].
//
// Parameters:
//   - open: the constructor, such as [output.OpenNull].
//
// Returns:
//   - Opener: the opener.
func OutputOf[S output.DeviceSink](
	open func(ctx context.Context, opts output.Options, src output.FrameSource) (S, error),
) Opener {
	return func(ctx context.Context, opts output.Options, src output.FrameSource) (output.DeviceSink, error) {
		sink, err := open(ctx, opts, src)
		if err != nil {
			return nil, err
		}

		return sink, nil
	}
}

// openOutput opens the audio output and the engine that feeds it, choosing between outs as
// [Open] describes.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - name: the name the mixer shows.
//   - rate: the rate, or 0 for auto.
//   - outs: the outputs to choose between.
//
// Returns:
//   - *Engine: the engine.
//   - output.DeviceSink: the output.
//   - error: the device failure.
//
//nolint:ireturn // The output that follows the tracks' rates and the one at one rate share the interface.
func openOutput(ctx context.Context, name string, rate int, outs outputs) (*Engine, output.DeviceSink, error) {
	opts := output.Options{AppName: name, SampleRate: rate, DeviceBuffer: 0, StreamBuffer: streamBuffer}

	if rate <= 0 {
		opts.SampleRate = output.DefaultSampleRate

		engine := newEngine(opts.SampleRate)

		engine.follow = true

		// Where no output follows the rates, auto plays at the default rate.
		sink, err := outs.following(ctx, opts, engine)
		if err == nil {
			return engine, sink, nil
		}
	}

	engine := newEngine(opts.SampleRate)

	sink, err := outs.fixed(ctx, opts, engine)
	if err != nil {
		return nil, nil, err
	}

	return engine, sink, nil
}

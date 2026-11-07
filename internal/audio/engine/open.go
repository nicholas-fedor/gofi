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
	// AppName is the name the OS audio mixer shows for the output.
	AppName string
	// SampleRate is the rate the output plays at, or 0 for auto. Auto plays each track at its own
	// rate where the sound server lets gofi change the rate.
	SampleRate int
	// Null plays into a null output that opens no device, as the end-to-end tests do.
	Null bool
}

// opener opens an output that plays what src streams.
type opener func(ctx context.Context, opts output.Options, src output.FrameSource) (output.DeviceSink, error)

// outputs are the two outputs [Open] chooses between.
type outputs struct {
	// following opens an output that follows each track's rate, or fails where the sound server
	// offers none.
	following opener
	// fixed opens an output at one rate.
	fixed opener
}

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// Open opens the audio output and the engine that feeds it. For auto, it opens an output that
// follows each track's rate where one opens, or else an output at the default rate. For a fixed
// rate, it opens an output at that rate.
//
// Parameters:
//   - ctx: the output's lifetime.
//   - opts: the rate, the name the mixer shows and whether to play into the null output.
//
// Returns:
//   - *Engine: the engine, which follows the tracks' rates when its output does.
//   - output.DeviceSink: the output.
//   - error: the device failure.
//
//nolint:ireturn // The output that follows the tracks' rates and the one at one rate share the interface.
func Open(ctx context.Context, opts OpenOptions) (*Engine, output.DeviceSink, error) {
	outs := deviceOutputs()
	if opts.Null {
		outs = nullOutputs()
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
	if e.Follows() {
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
	return outputs{following: sinkOf(output.OpenFollowing), fixed: sinkOf(output.Open)}
}

// nullOutputs returns the null output in both roles. In auto it follows the tracks' rates, as a
// sound server's output does. Otherwise it plays at the rate a setting fixes.
//
// Returns:
//   - outputs: the outputs.
func nullOutputs() outputs {
	return outputs{following: sinkOf(output.OpenNull), fixed: sinkOf(output.OpenNull)}
}

// sinkOf turns the constructor of one output into an opener.
//
// Parameters:
//   - open: the constructor.
//
// Returns:
//   - opener: the opener.
func sinkOf[S output.DeviceSink](
	open func(ctx context.Context, opts output.Options, src output.FrameSource) (S, error),
) opener {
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

		engine := NewFollowingEngine(opts.SampleRate)

		// Where no output follows the rates, auto plays at the default rate.
		sink, err := outs.following(ctx, opts, engine)
		if err == nil {
			return engine, sink, nil
		}
	}

	engine := NewEngine(opts.SampleRate)

	sink, err := outs.fixed(ctx, opts, engine)
	if err != nil {
		return nil, nil, err
	}

	return engine, sink, nil
}

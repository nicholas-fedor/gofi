// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"errors"
	"fmt"

	"github.com/gopxl/beep/v2"
)

// Guarded is a streamer that turns a panic of the streamer it wraps into its failure, so that a
// malformed file ends its track rather than gofi. The engine streams each track through one.
type Guarded struct {
	// src is the streamer.
	src beep.Streamer
	// err is the panic's failure, or nil.
	err error
}

// errDecoderPanic is wrapped by the failure of a track whose decoder panicked, such as on a
// malformed file.
var errDecoderPanic = errors.New("the decoder panicked")

// Guard wraps a streamer in one that turns its panic into its failure.
//
// Parameters:
//   - src: the streamer.
//
// Returns:
//   - *Guarded: the guarded streamer.
func Guard(src beep.Streamer) *Guarded {
	return &Guarded{src: src, err: nil}
}

// Err returns the panic's failure, or the streamer's.
//
// Returns:
//   - error: the failure, or nil.
func (g *Guarded) Err() error {
	if g.err != nil {
		return g.err
	}

	return g.src.Err() //nolint:wrapcheck // The streamer's failure passes through as it is.
}

// Stream streams from the streamer, which after a panic gives nothing more.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled, or 0 when the streamer panicked.
//   - bool: false once the streamer ended or panicked.
//
//nolint:nonamedreturns // The deferred recover sets them.
func (g *Guarded) Stream(samples [][2]float64) (filled int, ok bool) {
	if g.err != nil {
		return 0, false
	}

	defer func() {
		if cause := recover(); cause != nil {
			g.err = fmt.Errorf("%w: %v", errDecoderPanic, cause)
			filled, ok = 0, false
		}
	}()

	return g.src.Stream(samples)
}

// SeekGuarded moves a decoder to a frame and turns a panic of its seek into a failure.
//
// Parameters:
//   - stream: the decoder.
//   - frame: the frame.
//
// Returns:
//   - error: a failure saying the decoder panicked, or the failure of the seek.
//
//nolint:nonamedreturns // The deferred recover sets it.
func SeekGuarded(stream beep.StreamSeeker, frame int) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%w: %v", errDecoderPanic, cause)
		}
	}()

	return stream.Seek(frame) //nolint:wrapcheck // The caller wraps the seek's failure.
}

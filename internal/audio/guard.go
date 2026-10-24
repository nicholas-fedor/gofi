// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"errors"
	"fmt"

	"github.com/gopxl/beep/v2"
)

// guarded is a streamer that turns a panic of the streamer it wraps into its failure, so a
// malformed file ends its track rather than gofi. The engine streams each track through one.
type guarded struct {
	// src is the streamer.
	src beep.Streamer
	// err is the panic's failure, or nil.
	err error
}

// ErrDecoderPanic is wrapped by the failure of a track whose decoder panicked, such as on a
// malformed file.
var ErrDecoderPanic = errors.New("the decoder panicked")

// Err returns the panic's failure, or the streamer's.
//
// Returns:
//   - error: the failure, or nil.
func (g *guarded) Err() error {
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
func (g *guarded) Stream(samples [][2]float64) (filled int, ok bool) {
	if g.err != nil {
		return 0, false
	}

	defer func() {
		if cause := recover(); cause != nil {
			g.err = fmt.Errorf("%w: %v", ErrDecoderPanic, cause)
			filled, ok = 0, false
		}
	}()

	return g.src.Stream(samples)
}

// seekGuarded moves a decoder to a frame, turning a panic of its seek into a failure.
//
// Parameters:
//   - stream: the decoder.
//   - frame: the frame.
//
// Returns:
//   - error: an error wrapping [ErrDecoderPanic], or the seek's failure.
//
//nolint:nonamedreturns // The deferred recover sets it.
func seekGuarded(stream beep.StreamSeeker, frame int) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%w: %v", ErrDecoderPanic, cause)
		}
	}()

	return stream.Seek(frame) //nolint:wrapcheck // The caller wraps the seek's failure.
}

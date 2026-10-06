// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"encoding/binary"
	"io"
	"math"
)

const (
	// channels is the number of output channels.
	channels = 2
	// bytesPerSample is the size of one float32 sample.
	bytesPerSample = 4
	// bytesPerFrame is the size of one interleaved float32 stereo frame.
	bytesPerFrame = channels * bytesPerSample
)

var _ io.ReadSeeker = (*pcmReader)(nil)

// pcmReader adapts a [FrameSource] to the little-endian float32 byte stream that the device
// backend reads. Its Seek method is the flush hook: the backend calls it after discarding
// buffered audio and while no Read is in flight.
type pcmReader struct {
	src     FrameSource
	onFlush func()
	frames  [][2]float64
}

// newPCMReader returns a reader that pulls frames from src.
func newPCMReader(src FrameSource) *pcmReader {
	return &pcmReader{src: src}
}

// Read fills p with whole frames from the source. It never returns an error, because the backend
// closes a stream permanently on any error other than io.EOF.
func (r *pcmReader) Read(p []byte) (int, error) {
	n := len(p) / bytesPerFrame
	if n == 0 {
		return 0, nil
	}

	if cap(r.frames) < n {
		r.frames = make([][2]float64, n)
	}

	frames := r.frames[:n]
	r.src.Stream(frames)

	for i, frame := range frames {
		off := i * bytesPerFrame
		binary.LittleEndian.PutUint32(p[off:], math.Float32bits(float32(frame[0])))
		binary.LittleEndian.PutUint32(p[off+bytesPerSample:], math.Float32bits(float32(frame[1])))
	}

	return n * bytesPerFrame, nil
}

// Seek runs the pending flush callback. The offset is ignored because positions are tracked by
// the frame source, not by the byte stream.
func (r *pcmReader) Seek(_ int64, _ int) (int64, error) {
	if r.onFlush != nil {
		r.onFlush()
	}

	return 0, nil
}

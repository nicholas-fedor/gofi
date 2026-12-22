// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"encoding/binary"
	"io"
	"math"
)

// pcmReader adapts a [FrameSource] to the little-endian float32 byte stream that the device backend
// reads, with its Seek method as the flush hook. The backend calls it after discarding buffered
// audio and while no Read is in flight.
type pcmReader struct {
	src     FrameSource
	onFlush func()
	frames  [][2]float64
}

const (
	// channels is the number of output channels.
	channels = 2
	// bytesPerSample is the size of one float32 sample.
	bytesPerSample = 4
	// bytesPerFrame is the size of one interleaved float32 stereo frame.
	bytesPerFrame = channels * bytesPerSample
)

var _ io.ReadSeeker = (*pcmReader)(nil)

// newPCMReader returns a reader that pulls frames from a frame source.
//
// Parameters:
//   - src: the frame source.
//
// Returns:
//   - *pcmReader: the reader.
func newPCMReader(src FrameSource) *pcmReader {
	return &pcmReader{src: src, onFlush: nil, frames: nil}
}

// Read fills a buffer with whole frames from the source. It never returns an error, because the
// backend closes a stream permanently on any error other than [io.EOF].
//
// Parameters:
//   - buf: the buffer. Bytes past its last whole frame are left alone.
//
// Returns:
//   - int: how many bytes were filled.
//   - error: always nil.
func (r *pcmReader) Read(buf []byte) (int, error) {
	count := len(buf) / bytesPerFrame
	if count == 0 {
		return 0, nil
	}

	if cap(r.frames) < count {
		r.frames = make([][2]float64, 0, count)[:count]
	}

	frames := r.frames[:count]
	r.src.Stream(frames)

	for i, frame := range frames {
		off := i * bytesPerFrame
		binary.LittleEndian.PutUint32(buf[off:], math.Float32bits(float32(frame[0])))
		binary.LittleEndian.PutUint32(buf[off+bytesPerSample:], math.Float32bits(float32(frame[1])))
	}

	return count * bytesPerFrame, nil
}

// Seek runs the pending flush callback. The offset is ignored because positions are tracked by the
// frame source, not by the byte stream.
//
// Returns:
//   - int64: always 0.
//   - error: always nil.
func (r *pcmReader) Seek(_ int64, _ int) (int64, error) {
	if r.onFlush != nil {
		r.onFlush()
	}

	return 0, nil
}

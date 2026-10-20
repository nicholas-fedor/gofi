// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"image/png"
	"io"
	"sync"
)

// encoderPool keeps the buffers of a PNG encoder between covers, so each one does not allocate
// a compressor of its own.
type encoderPool struct {
	// pool holds the buffers.
	pool sync.Pool
}

// countingWriter counts the bytes written through it.
type countingWriter struct {
	// w receives the bytes.
	w io.Writer
	// n is how many bytes were written.
	n int64
}

// Get returns buffers to encode with, or nil for the encoder to allocate them.
//
// Returns:
//   - *[png.EncoderBuffer]: the buffers, or nil.
func (p *encoderPool) Get() *png.EncoderBuffer {
	buf, ok := p.pool.Get().(*png.EncoderBuffer)
	if !ok {
		return nil
	}

	return buf
}

// Put keeps buffers for the next encode.
//
// Parameters:
//   - buf: the buffers.
func (p *encoderPool) Put(buf *png.EncoderBuffer) {
	p.pool.Put(buf)
}

// Write writes p and counts it.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many bytes were written.
//   - error: the write failure.
func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)

	w.n += int64(n)

	return n, err //nolint:wrapcheck // The writer passes its destination's errors on as they are.
}

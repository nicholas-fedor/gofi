// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"image/png"
	"sync"
)

// encoderPool keeps the buffers of a PNG encoder between covers, so each one does not allocate
// a compressor of its own.
type encoderPool struct {
	// pool holds the buffers.
	pool sync.Pool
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

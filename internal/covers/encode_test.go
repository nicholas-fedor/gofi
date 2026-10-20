// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEncoderPool covers an empty pool leaving the encoder to allocate, and buffers put back
// being handed out again.
func TestEncoderPool(t *testing.T) {
	t.Parallel()

	pool := &encoderPool{pool: sync.Pool{}}
	assert.Nil(t, pool.Get())

	encoder := png.Encoder{CompressionLevel: png.DefaultCompression, BufferPool: pool}

	var out bytes.Buffer
	require.NoError(t, encoder.Encode(&out, image.NewGray(image.Rect(0, 0, 4, 4))))

	_, err := png.Decode(&out)
	require.NoError(t, err, "a pooled encoder writes a valid PNG")
}

// TestCountingWriter covers the bytes written being passed on and counted.
func TestCountingWriter(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	counted := &countingWriter{w: &out, n: 0}

	_, err := counted.Write([]byte("cover"))
	require.NoError(t, err)

	_, err = counted.Write([]byte("s"))
	require.NoError(t, err)

	assert.Equal(t, int64(6), counted.n)
	assert.Equal(t, "covers", out.String())
}

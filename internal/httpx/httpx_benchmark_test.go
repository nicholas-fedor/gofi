// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

// network is an endless response body that answers each read with up to a network packet's
// worth of bytes, as a socket does.
type network struct{}

// Read fills up to 1,448 bytes of p.
//
// Parameters:
//   - p: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: nil.
func (network) Read(p []byte) (int, error) {
	n := min(len(p), 1448)
	for i := range p[:n] {
		p[i] = byte(i)
	}

	return n, nil
}

// Close does nothing.
//
// Returns:
//   - error: nil.
func (network) Close() error { return nil }

// BenchmarkReadAhead measures a decoder reading a stream through the read-ahead buffer in reads
// of one MP3 frame, about 418 bytes, while the buffer is kept full, and reports the cost per
// megabyte read.
func BenchmarkReadAhead(b *testing.B) {
	ahead := NewReadAhead(network{}, DefaultReadAhead)
	b.Cleanup(func() { _ = ahead.Close() })

	require.NoError(b, ahead.Prime(b.Context(), DefaultReadAhead))

	frame := make([]byte, 418)

	b.SetBytes(int64(len(frame)))
	b.ReportAllocs()

	for b.Loop() {
		_, err := io.ReadFull(ahead, frame)
		require.NoError(b, err)
	}
}

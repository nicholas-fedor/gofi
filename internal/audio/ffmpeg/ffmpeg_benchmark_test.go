// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bufio"
	"testing"

	"github.com/stretchr/testify/require"
)

// endless reads the same bytes over and over, never ending.
type endless struct {
	// data is the bytes.
	data []byte
	// at is where the next read starts in data.
	at int
}

// Read fills p from data, starting over at its end.
//
// Parameters:
//   - p: where the bytes go.
//
// Returns:
//   - int: len(p).
//   - error: nil.
func (e *endless) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		copied := copy(p[n:], e.data[e.at:])
		n += copied
		e.at = (e.at + copied) % len(e.data)
	}

	return len(p), nil
}

// BenchmarkFFmpegStream measures turning ffmpeg's output into frames, one device read of 4,096
// frames at a time. Every AAC, Opus, and ALAC track plays this way. The output comes from memory,
// so only gofi's share of the work shows.
func BenchmarkFFmpegStream(b *testing.B) {
	pcm := make([]byte, 64<<10)
	for i := range pcm {
		pcm[i] = byte(i * 7)
	}

	stream := &ffmpegStream{proc: &ffmpegProcess{out: bufio.NewReader(&endless{data: pcm, at: 0})}}
	samples := make([][2]float64, 4096)

	b.SetBytes(int64(len(samples)) * frameBytes)
	b.ReportAllocs()

	for b.Loop() {
		n, ok := stream.Stream(samples)
		require.True(b, ok)
		require.Len(b, samples[:n], len(samples))
	}
}

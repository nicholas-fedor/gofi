// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestFLACFile covers the FLAC fixture through gofi's own decoder: it declares its length and
// rate, and every frame decodes, a short last frame among them. That holds for a length that
// fills its last frame as well.
func TestFLACFile(t *testing.T) {
	t.Parallel()

	for _, length := range []time.Duration{3 * time.Second, flacBlock * time.Second / flacRate} {
		t.Run(length.String(), func(t *testing.T) {
			t.Parallel()

			decoded, err := decode.Decode(t.Context(), io.NopCloser(bytes.NewReader(flacFile(length))), media.CodecFLAC)
			require.NoError(t, err)

			t.Cleanup(func() { _ = decoded.Stream.Close() })

			assert.Equal(t, beep.SampleRate(flacRate), decoded.Format.SampleRate)
			assert.Equal(t, length, decoded.Duration())

			read := 0
			samples := make([][2]float64, 1024)

			for {
				n, ok := decoded.Stream.Stream(samples)
				read += n

				if !ok {
					break
				}
			}

			require.NoError(t, decoded.Stream.Err())
			assert.Equal(t, decoded.Frames, read)
		})
	}
}

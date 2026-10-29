// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// BenchmarkDecode measures decoding each codec gofi decodes itself. It decodes the whole of a
// short fixture, a device read of 4,096 frames at a time. It reports the cost per second of audio.
func BenchmarkDecode(b *testing.B) {
	for _, tc := range []struct {
		// file is the fixture.
		file string
		// codec is its codec.
		codec media.Codec
	}{
		{file: "s16-44k-stereo.flac", codec: media.CodecFLAC},
		{file: "s24-96k-stereo.flac", codec: media.CodecFLAC},
		{file: "vbr-art.mp3", codec: media.CodecMP3},
		{file: "vorbis-44k.ogg", codec: media.CodecOgg},
		{file: "s16-44k.wav", codec: media.CodecWAV},
	} {
		b.Run(tc.file, func(b *testing.B) {
			path := filepath.Join("..", "testdata", tc.file)
			samples := make([][2]float64, 4096)
			seconds := 0.0

			b.ReportAllocs()

			for b.Loop() {
				file, err := os.Open(path)
				require.NoError(b, err)

				dec, err := Decode(b.Context(), file, tc.codec)
				require.NoError(b, err)

				frames := 0

				for {
					n, ok := dec.Stream.Stream(samples)
					frames += n

					if !ok {
						break
					}
				}

				require.NoError(b, dec.Stream.Close())

				seconds += float64(frames) / float64(dec.Format.SampleRate)
			}

			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/seconds, "ns/audio-s")
		})
	}
}

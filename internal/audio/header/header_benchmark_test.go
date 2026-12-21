// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package header

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// BenchmarkProbe measures probing an open file of each container, which is what the library scanner
// adds to reading each new or changed file.
//
// The file stays in the page cache, so this is the probe's own cost of a few small reads and the
// parsing. The MP4 files keep their movie box at the end, after the audio.
func BenchmarkProbe(b *testing.B) {
	for _, name := range []string{
		"s16-44k-stereo.flac", "s24-44k.wav", "vbr-art.mp3", "vorbis-44k.ogg", "opus-44k.opus",
		"aac-44k.m4a", "alac-s24-96k.m4a",
	} {
		b.Run(name, func(b *testing.B) {
			file, err := os.Open(filepath.Join("..", "testdata", name))
			require.NoError(b, err)
			b.Cleanup(func() { _ = file.Close() })

			for b.Loop() {
				_, err = Probe(b.Context(), file)
				require.NoError(b, err)
			}
		})
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// TestHeaderLength covers the lengths a stream header gives:
//   - a FLAC and an MP3 header that count their samples.
//   - a stream too long for nanoseconds in one product.
//   - no length from a header without a count, without a rate, of another codec than the file's
//     name says, or of a codec whose header is not trusted for it.
func TestHeaderLength(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		codec  audio.Codec
		format header.Info
		want   time.Duration
		ok     bool
	}{
		"flac": {
			codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 66_150},
			want: 1500 * time.Millisecond, ok: true,
		},
		"mp3": {
			codec: audio.CodecMP3, format: header.Info{Codec: "MP3", SampleRate: 22_050, Samples: 22 * 576},
			want: 574_693_877 * time.Nanosecond, ok: true,
		},
		"long": {
			codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 192_000, Samples: 1 << 35},
			want: 178_956*time.Second + 970_666_666*time.Nanosecond, ok: true,
		},
		"no count":    {codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100}},
		"no rate":     {codec: audio.CodecMP3, format: header.Info{Codec: "MP3", Samples: 1}},
		"other codec": {codec: audio.CodecMP3, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 1}},
		"wav":         {codec: audio.CodecWAV, format: header.Info{Codec: "WAV", SampleRate: 44_100, Samples: 1}},
	} {
		got, ok := headerLength(tc.codec, tc.format)
		assert.Equal(t, tc.ok, ok, name)
		assert.Equal(t, tc.want, got, name)
	}
}

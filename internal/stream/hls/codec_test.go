// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCodecLabel covers labeling a stream's codec:
//   - by the variant's first audio codec, skipping video codecs.
//   - AAC for any mp4a profile, and MP3 for its MPEG-4 and MPEG-1 names.
//   - else by the segments' format.
//   - nothing for MPEG-TS whose variant says nothing.
func TestCodecLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// codecs are the variant's codecs.
		codecs []string
		// kind is the segments' format.
		kind container
		// want is the label.
		want string
	}{
		{name: "he-aac", codecs: []string{"mp4a.40.5"}, kind: 0, want: "AAC"},
		{name: "mp3 in mp4a", codecs: []string{"mp4a.40.34"}, kind: 0, want: "MP3"},
		{name: "mp3 by object type", codecs: []string{"MP4A.6B"}, kind: 0, want: "MP3"},
		{name: "video first", codecs: []string{"avc1.4d401f", "ec-3"}, kind: 0, want: "EAC3"},
		{name: "opus", codecs: []string{"opus"}, kind: 0, want: "OPUS"},
		{name: "adts", codecs: nil, kind: containerADTS, want: "AAC"},
		{name: "packed mp3", codecs: nil, kind: containerMP3, want: "MP3"},
		{name: "ts", codecs: nil, kind: containerTS, want: ""},
		{name: "unknown", codecs: nil, kind: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, codecLabel(tt.codecs, tt.kind))
		})
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// Codec labels.
const (
	// labelAAC labels AAC audio.
	labelAAC = "AAC"
	// labelMP3 labels MP3 audio.
	labelMP3 = "MP3"
)

// codecLabels labels the audio codecs other than AAC, by their lower-case names in a CODECS
// attribute.
var codecLabels = map[string]string{
	"mp4a.40.34": labelMP3, "mp4a.6b": labelMP3, "mp4a.69": labelMP3, "mp3": labelMP3, "ac-3": "AC3",
	"ec-3": "EAC3", "opus": "OPUS", "flac": "FLAC", "alac": "ALAC",
}

// codecLabel labels a stream's codec for display.
//
// Parameters:
//   - codecs: the variant's codecs, or none when unknown.
//   - kind: the segments' format, or 0 when unknown.
//
// Returns:
//   - string: the label of the first audio codec, such as AAC or MP3, else the one the format
//     implies, or "".
func codecLabel(codecs []string, kind container) string {
	for _, codec := range playlist.AudioOnly(codecs) {
		lower := strings.ToLower(codec)

		if label, ok := codecLabels[lower]; ok {
			return label
		}

		if strings.HasPrefix(lower, "mp4a") {
			return labelAAC
		}
	}

	switch kind {
	case containerADTS:
		return labelAAC
	case containerMP3:
		return labelMP3
	case containerTS:
		return ""
	default:
		return ""
	}
}

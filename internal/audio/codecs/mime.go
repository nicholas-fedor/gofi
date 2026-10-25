// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package codecs

import (
	"mime"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// types maps the media types servers send to the codec of their audio.
var types = map[string]media.Codec{
	"audio/flac":      media.CodecFLAC,
	"audio/x-flac":    media.CodecFLAC,
	"audio/mpeg":      media.CodecMP3,
	"audio/mp3":       media.CodecMP3,
	"audio/ogg":       media.CodecOgg,
	"audio/vorbis":    media.CodecOgg,
	"application/ogg": media.CodecOgg,
	"audio/wav":       media.CodecWAV,
	"audio/x-wav":     media.CodecWAV,
	"audio/wave":      media.CodecWAV,
	"audio/aac":       media.CodecAAC,
	"audio/aacp":      media.CodecAAC,
	"audio/x-aac":     media.CodecAAC,
	"audio/mp4":       media.CodecM4A,
	"audio/x-m4a":     media.CodecM4A,
	"audio/opus":      media.CodecOpus,
	"audio/webm":      media.CodecWebM,
	"audio/aiff":      media.CodecAIFF,
	"audio/x-aiff":    media.CodecAIFF,
	"audio/ape":       media.CodecAPE,
	"audio/x-ape":     media.CodecAPE,
	"audio/wavpack":   media.CodecWavPack,
	"audio/x-wavpack": media.CodecWavPack,
}

// ForMIME returns the codec of the audio a media type names, with any parameters and in any
// case.
//
// Parameters:
//   - contentType: the media type, such as a Content-Type header.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown] for a type that is not audio gofi knows.
func ForMIME(contentType string) media.Codec {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return media.CodecUnknown
	}

	return types[strings.ToLower(mediaType)]
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"mime"
	"strings"
)

// types maps the media types servers send to the codec of their audio.
var types = map[string]Codec{
	"audio/flac":      CodecFLAC,
	"audio/x-flac":    CodecFLAC,
	"audio/mpeg":      CodecMP3,
	"audio/mp3":       CodecMP3,
	"audio/ogg":       CodecOgg,
	"audio/vorbis":    CodecOgg,
	"application/ogg": CodecOgg,
	"audio/wav":       CodecWAV,
	"audio/x-wav":     CodecWAV,
	"audio/wave":      CodecWAV,
	"audio/aac":       CodecAAC,
	"audio/aacp":      CodecAAC,
	"audio/x-aac":     CodecAAC,
	"audio/mp4":       CodecM4A,
	"audio/x-m4a":     CodecM4A,
	"audio/opus":      CodecOpus,
	"audio/webm":      CodecWebM,
	"audio/aiff":      CodecAIFF,
	"audio/x-aiff":    CodecAIFF,
	"audio/ape":       CodecAPE,
	"audio/x-ape":     CodecAPE,
	"audio/wavpack":   CodecWavPack,
	"audio/x-wavpack": CodecWavPack,
}

// CodecForMIME returns the codec of the audio a media type names, with any parameters and in any
// case.
//
// Parameters:
//   - contentType: the media type, such as a Content-Type header.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown] for a type that is not audio gofi knows.
func CodecForMIME(contentType string) Codec {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return CodecUnknown
	}

	return types[strings.ToLower(mediaType)]
}

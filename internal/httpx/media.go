// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"mime"
	"strings"
)

// extensions maps the media types servers send to the file extension gofi decodes by.
var extensions = map[string]string{
	"audio/flac":      ".flac",
	"audio/x-flac":    ".flac",
	"audio/mpeg":      ".mp3",
	"audio/mp3":       ".mp3",
	"audio/ogg":       ".ogg",
	"audio/vorbis":    ".ogg",
	"application/ogg": ".ogg",
	"audio/wav":       ".wav",
	"audio/x-wav":     ".wav",
	"audio/wave":      ".wav",
	"audio/aac":       ".aac",
	"audio/aacp":      ".aac",
	"audio/x-aac":     ".aac",
	"audio/mp4":       ".m4a",
	"audio/x-m4a":     ".m4a",
	"audio/opus":      ".opus",
	"audio/webm":      ".webm",
	"audio/aiff":      ".aiff",
	"audio/x-aiff":    ".aiff",
	"audio/ape":       ".ape",
	"audio/x-ape":     ".ape",
	"audio/wavpack":   ".wv",
	"audio/x-wavpack": ".wv",
}

// AudioExtension returns the file extension for an audio media type, so a stream can be
// decoded by name like a file.
//
// Parameters:
//   - contentType: the Content-Type header, parameters allowed.
//
// Returns:
//   - string: the extension with its dot, such as ".flac".
//   - bool: whether gofi decodes the type.
func AudioExtension(contentType string) (string, bool) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", false
	}

	ext, ok := extensions[strings.ToLower(mediaType)]

	return ext, ok
}

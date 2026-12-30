// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"strings"
)

// Picture is a picture in a tag.
type Picture struct {
	// MediaType is the media type as the tag names it, such as "image/jpeg", or "-->" when Data is a link.
	MediaType string
	// Data is the image.
	Data []byte
	// Type says what the picture shows, by the numbers that FLAC pictures use too. A front cover is 3.
	Type byte
}

const (
	// formatSize is the size of the image format in an ID3v2.2 picture frame.
	formatSize = 3
	// linkFormat is the image format of a link.
	linkFormat = "-->"
	// imagePrefix starts the media type of an image.
	imagePrefix = "image/"
)

// Picture returns the picture of an APIC frame.
//
// Returns:
//   - Picture: the picture, whose Data shares the frame's memory.
//   - bool: false for a frame that ends before its picture does.
func (f Frame) Picture() (Picture, bool) {
	encoding, rest := f.encoded()

	var mediaType string

	if f.short {
		if len(rest) < formatSize {
			return Picture{}, false
		}

		mediaType, rest = formatType(string(rest[:formatSize])), rest[formatSize:]
	} else {
		stored, after, ok := bytes.Cut(rest, []byte(nul))
		if !ok {
			return Picture{}, false
		}

		mediaType, rest = latin1(stored), after
	}

	if len(rest) == 0 {
		return Picture{}, false
	}

	_, data := cutText(encoding, rest[1:])

	return Picture{MediaType: mediaType, Data: data, Type: rest[0]}, len(data) > 0
}

// formatType returns the media type of an ID3v2.2 image format.
//
// Parameters:
//   - format: the format, such as "JPG" or "PNG".
//
// Returns:
//   - string: the media type, or the format itself for a link.
func formatType(format string) string {
	format = strings.ToLower(format)

	switch format {
	case linkFormat:
		return format
	case "jpg":
		return imagePrefix + "jpeg"
	default:
		return imagePrefix + format
	}
}

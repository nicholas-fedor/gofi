// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"fmt"
	"path"
	"strings"
)

// Decoder names what decodes a codec: gofi itself, ffmpeg, or nothing until ffmpeg is installed.
type Decoder int

// Decoders. DecoderUnknown is the zero value.
const (
	// DecoderUnknown means the codec is not known, so neither gofi nor ffmpeg is sure to decode it.
	DecoderUnknown Decoder = iota
	// DecoderNative means gofi decodes the codec itself.
	DecoderNative
	// DecoderFFmpeg means ffmpeg decodes the codec.
	DecoderFFmpeg
	// DecoderNeedsFFmpeg means only ffmpeg decodes the codec, and it is not installed.
	DecoderNeedsFFmpeg
)

// String names the decoder for display.
//
// Returns:
//   - string: native, ffmpeg, needs ffmpeg or unknown.
func (d Decoder) String() string {
	switch d {
	case DecoderNative:
		return "native"
	case DecoderFFmpeg:
		return "ffmpeg"
	case DecoderNeedsFFmpeg:
		return "needs ffmpeg"
	case DecoderUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("decoder(%d)", int(d))
	}
}

// CodecLabel returns the label that names a file's codec for display, in upper case: the codec
// gofi decodes it with, such as MP3 or VORBIS, or the file format when ffmpeg decodes it, such as
// AAC or M4A.
//
// Parameters:
//   - name: a file name or path, whose extension gives the codec.
//
// Returns:
//   - string: the label, or "" for a name without an extension.
func CodecLabel(name string) string {
	codec := CodecForName(name)
	if codec == CodecFFmpeg || codec == CodecUnknown {
		return strings.ToUpper(strings.TrimPrefix(path.Ext(name), "."))
	}

	return strings.ToUpper(codec.String())
}

// DecoderFor reports what decodes the codec a label names, such as a station's stored codec or a
// track's format.
//
// Parameters:
//   - label: the codec label, such as MP3, AAC or VORBIS, in any case.
//   - ff: the ffmpeg decoder, or nil when ffmpeg is not installed.
//
// Returns:
//   - Decoder: what decodes the codec, or [DecoderUnknown] for a label no decoder is known for.
func DecoderFor(label string, ff *FFmpeg) Decoder {
	switch codecForLabel(label) {
	case CodecMP3, CodecFLAC, CodecVorbis, CodecWAV:
		return DecoderNative
	case CodecFFmpeg:
		if ff == nil {
			return DecoderNeedsFFmpeg
		}

		return DecoderFFmpeg
	case CodecUnknown:
		return DecoderUnknown
	default:
		return DecoderUnknown
	}
}

// codecForLabel returns the codec a label names. A label is a file extension, as [CodecLabel]
// gives for formats ffmpeg decodes, or a codec name, as it gives for the codecs gofi decodes and
// as servers report them.
//
// Parameters:
//   - label: the codec label, in any case.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func codecForLabel(label string) Codec {
	label = strings.ToLower(strings.TrimSpace(label))

	switch label {
	case "vorbis":
		return CodecVorbis
	case "alac":
		return CodecFFmpeg
	case "":
		return CodecUnknown
	default:
		return CodecForName("." + label)
	}
}

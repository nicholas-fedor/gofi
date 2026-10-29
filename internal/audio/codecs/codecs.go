// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package codecs

import (
	"path"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// fileFormats maps the extensions of the file formats ffmpeg decodes to their codecs.
var fileFormats = map[string]media.Codec{
	".aac": media.CodecAAC, ".m4a": media.CodecM4A, ".m4b": media.CodecM4B, ".mp4": media.CodecMP4,
	".webm": media.CodecWebM, ".mka": media.CodecMKA, ".wma": media.CodecWMA, ".aif": media.CodecAIF,
	".aiff": media.CodecAIFF, ".ape": media.CodecAPE, ".wv": media.CodecWavPack,
}

// ForExtension returns the codec a file extension names, in any case.
//
// Parameters:
//   - ext: the extension with its dot, such as .flac.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown].
func ForExtension(ext string) media.Codec {
	switch strings.ToLower(ext) {
	case ".mp3":
		return media.CodecMP3
	case ".flac":
		return media.CodecFLAC
	case ".ogg", ".oga":
		return media.CodecOgg
	case ".wav":
		return media.CodecWAV
	case ".opus":
		return media.CodecOpus
	default:
		return fileFormat(strings.ToLower(ext))
	}
}

// ForName returns the codec a file name or path names by its extension.
//
// Parameters:
//   - name: the name, such as track.flac.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown].
func ForName(name string) media.Codec {
	return ForExtension(path.Ext(name))
}

// ForLabel returns the codec a label names, in any case. A label is a codec name or a file
// extension without its dot. Codec names are as servers report codecs and as
// [media.Codec.String] gives them.
//
// Parameters:
//   - label: the label, such as FLAC, vorbis or m4a.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown].
func ForLabel(label string) media.Codec {
	label = strings.ToLower(strings.TrimSpace(label))

	switch label {
	case "vorbis":
		return media.CodecOgg
	case "alac":
		return media.CodecALAC
	case "":
		return media.CodecUnknown
	default:
		return ForExtension("." + label)
	}
}

// Extension returns the extension a file of a codec is usually named with.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - string: the extension with its dot, such as .flac, or "" for a codec with none.
func Extension(codec media.Codec) string {
	switch codec {
	case media.CodecMP3:
		return ".mp3"
	case media.CodecFLAC:
		return ".flac"
	case media.CodecOgg, media.CodecVorbis, media.CodecOggFLAC:
		return ".ogg"
	case media.CodecOpus:
		return ".opus"
	case media.CodecWAV:
		return ".wav"
	case media.CodecUnknown, media.CodecALAC:
		return ""
	default:
		return "." + strings.ToLower(codec.String())
	}
}

// fileFormat returns the codec of a file format ffmpeg decodes, by its extension.
//
// Parameters:
//   - ext: the extension with its dot, in lower case.
//
// Returns:
//   - media.Codec: the codec, or [media.CodecUnknown].
func fileFormat(ext string) media.Codec {
	return fileFormats[ext]
}

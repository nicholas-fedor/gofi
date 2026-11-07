// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"path"
	"strings"
)

// fileFormats maps the extensions of the file formats ffmpeg decodes to their codecs.
var fileFormats = map[string]Codec{
	".aac": CodecAAC, ".m4a": CodecM4A, ".m4b": CodecM4B, ".mp4": CodecMP4,
	".webm": CodecWebM, ".mka": CodecMKA, ".wma": CodecWMA, ".aif": CodecAIF,
	".aiff": CodecAIFF, ".ape": CodecAPE, ".wv": CodecWavPack,
}

// CodecForExtension returns the codec a file extension names, in any case.
//
// Parameters:
//   - ext: the extension with its dot, such as .flac.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForExtension(ext string) Codec {
	switch strings.ToLower(ext) {
	case ".mp3":
		return CodecMP3
	case ".flac":
		return CodecFLAC
	case ".ogg", ".oga":
		return CodecOgg
	case ".wav":
		return CodecWAV
	case ".opus":
		return CodecOpus
	default:
		return fileFormat(strings.ToLower(ext))
	}
}

// CodecForName returns the codec a file name or path names by its extension.
//
// Parameters:
//   - name: the name, such as track.flac.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForName(name string) Codec {
	return CodecForExtension(path.Ext(name))
}

// CodecForLabel returns the codec a label names, in any case. A label is a codec name or a file
// extension without its dot. Codec names are as servers report codecs and as
// [Codec.String] gives them.
//
// Parameters:
//   - label: the label, such as FLAC, vorbis or m4a.
//
// Returns:
//   - Codec: the codec, or [CodecUnknown].
func CodecForLabel(label string) Codec {
	label = strings.ToLower(strings.TrimSpace(label))

	switch label {
	case "vorbis":
		return CodecOgg
	case "alac":
		return CodecALAC
	case "":
		return CodecUnknown
	default:
		return CodecForExtension("." + label)
	}
}

// CodecExtension returns the extension a file of a codec is usually named with.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - string: the extension with its dot, such as .flac, or "" for a codec with none.
func CodecExtension(codec Codec) string {
	switch codec {
	case CodecMP3:
		return ".mp3"
	case CodecFLAC:
		return ".flac"
	case CodecOgg, CodecVorbis, CodecOggFLAC:
		return ".ogg"
	case CodecOpus:
		return ".opus"
	case CodecWAV:
		return ".wav"
	case CodecUnknown, CodecALAC:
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
//   - Codec: the codec, or [CodecUnknown].
func fileFormat(ext string) Codec {
	return fileFormats[ext]
}

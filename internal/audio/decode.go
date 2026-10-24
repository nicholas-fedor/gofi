// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

// Codec identifies an audio format that gofi decodes natively.
type Codec int

// Warning flags a format quirk that still plays, but not exactly as mastered.
type Warning int

// Decoded is an open decoder for one track.
type Decoded struct {
	// Stream yields stereo frames at Format.SampleRate. Closing it closes the source.
	Stream beep.StreamSeekCloser
	// Warnings lists format quirks found while opening.
	Warnings []Warning
	// Format is the stream's native format.
	Format beep.Format
	// Codec is the codec that decoded the stream.
	Codec Codec
	// Frames is the stream length in frames at Format.SampleRate, or 0 when unknown.
	Frames int
	// Seekable reports whether Stream.Seek can be used.
	Seekable bool
}

// Codecs. CodecUnknown is the zero value.
const (
	CodecUnknown Codec = iota
	CodecMP3
	CodecFLAC
	CodecVorbis
	CodecWAV
	// CodecFFmpeg is any format gofi decodes through ffmpeg, such as AAC, ALAC and Opus.
	CodecFFmpeg
)

// Decode warnings.
const (
	// WarnFrontChannelsOnly means a surround file plays its front left and right channels only.
	WarnFrontChannelsOnly Warning = iota + 1
	// WarnUnknownLength means the stream does not declare its length, so it cannot be sought.
	WarnUnknownLength
)

// maxSampleRate is the highest sample rate a stream may declare: twice DXD's 352.8 kHz and then
// some, past any audio, so a malformed header's rate never sizes a resampler.
const maxSampleRate = 768_000

// ErrUnsupportedCodec is returned by [Decode] for a codec gofi cannot decode natively.
var ErrUnsupportedCodec = errors.New("unsupported codec")

// ErrNeedsFFmpeg is returned for a format only ffmpeg decodes when it is not used.
var ErrNeedsFFmpeg = errors.New("this format needs ffmpeg (install it, then run gofi doctor)")

// errInvalidSampleRate is returned by [Decode] when a stream declares no sample rate, or one
// past the highest any audio uses.
var errInvalidSampleRate = errors.New("invalid sample rate")

// String returns the codec's short name.
func (c Codec) String() string {
	switch c {
	case CodecMP3:
		return "mp3"
	case CodecFLAC:
		return "flac"
	case CodecVorbis:
		return "vorbis"
	case CodecWAV:
		return "wav"
	case CodecFFmpeg:
		return "ffmpeg"
	case CodecUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("codec(%d)", int(c))
	}
}

// String describes the warning for display.
func (w Warning) String() string {
	switch w {
	case WarnFrontChannelsOnly:
		return "surround audio plays front left and right only"
	case WarnUnknownLength:
		return "length unknown, seeking disabled"
	default:
		return fmt.Sprintf("warning(%d)", int(w))
	}
}

// Duration returns the track length, or 0 when unknown.
func (d *Decoded) Duration() time.Duration {
	return d.Format.SampleRate.D(d.Frames)
}

// CodecForName returns the codec for a file name or path, based on its extension.
func CodecForName(name string) Codec {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp3":
		return CodecMP3
	case ".flac":
		return CodecFLAC
	case ".ogg", ".oga":
		return CodecVorbis
	case ".wav":
		return CodecWAV
	case ".m4a", ".m4b", ".mp4", ".aac", ".opus", ".webm", ".mka", ".wma", ".aif", ".aiff", ".ape", ".wv":
		return CodecFFmpeg
	default:
		return CodecUnknown
	}
}

// Decode opens a decoder for src.
//
// Decode takes ownership of src. On success, closing the returned stream closes src. On error,
// src is closed before Decode returns. Seeking needs src to implement [io.Seeker].
//
// Params:
//   - ctx: checked before any data is read.
//   - src: the encoded audio.
//   - codec: the codec of src.
//
// Returns:
//   - The open decoder, or an error if src cannot be decoded.
func Decode(ctx context.Context, src io.ReadCloser, codec Codec) (*Decoded, error) {
	err := ctx.Err()
	if err != nil {
		_ = src.Close()

		return nil, fmt.Errorf("decode %s: %w", codec, err)
	}

	checked, err := checkHeaders(src, codec)
	if err != nil {
		_ = src.Close()

		return nil, err
	}

	stream, format, err := decodeWith(checked, codec)
	if err != nil {
		// Some decoders close src on error and some do not, so close it again here. A second
		// Close only reports an error that does not matter.
		_ = src.Close()

		return nil, err
	}

	if !playsRate(int(format.SampleRate)) || format.NumChannels <= 0 {
		_ = stream.Close()

		return nil, fmt.Errorf("decode %s: %w", codec, errInvalidSampleRate)
	}

	dec := &Decoded{
		Stream:   stream,
		Warnings: nil,
		Format:   format,
		Codec:    codec,
		Frames:   max(stream.Len(), 0),
		Seekable: false,
	}

	_, isSeeker := src.(io.Seeker)

	dec.Seekable = isSeeker && dec.Frames > 0

	if format.NumChannels > channels {
		dec.Warnings = append(dec.Warnings, WarnFrontChannelsOnly)
	}

	if dec.Frames == 0 {
		dec.Warnings = append(dec.Warnings, WarnUnknownLength)
	}

	return dec, nil
}

// decodeWith runs the beep decoder for codec.
//
//nolint:ireturn // Each beep decoder returns its own concrete type behind this interface.
func decodeWith(src io.ReadCloser, codec Codec) (beep.StreamSeekCloser, beep.Format, error) {
	var (
		stream beep.StreamSeekCloser
		format beep.Format
		err    error
	)

	switch codec {
	case CodecMP3:
		stream, format, err = decodeMP3(src)
	case CodecFLAC:
		stream, format, err = flac.Decode(src)
	case CodecVorbis:
		stream, format, err = vorbis.Decode(src)
	case CodecWAV:
		stream, format, err = wav.Decode(src)
	case CodecFFmpeg:
		return nil, beep.Format{}, fmt.Errorf("decode: %w", ErrNeedsFFmpeg)
	case CodecUnknown:
		return nil, beep.Format{}, fmt.Errorf("decode: %w", ErrUnsupportedCodec)
	default:
		return nil, beep.Format{}, fmt.Errorf("decode: %w", ErrUnsupportedCodec)
	}

	// The beep decoders prefix their errors with the codec name.
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("decode %w", err)
	}

	return stream, format, nil
}

// playsRate reports whether a stream's declared sample rate is one audio uses.
//
// Parameters:
//   - rate: the rate in Hz.
//
// Returns:
//   - bool: true from 1 Hz up to [maxSampleRate].
func playsRate(rate int) bool {
	return rate > 0 && rate <= maxSampleRate
}

// checkHeaders checks the headers that a decoder sizes its reads and tables by, before it reads
// them: a WAV file's chunks and an Ogg stream's Vorbis setup headers.
//
// Parameters:
//   - src: the encoded audio.
//   - codec: its codec.
//
// Returns:
//   - [io.ReadCloser]: the audio from its start, whose Close closes src.
//   - error: the failure of a header a decoder would read unsafely.
func checkHeaders(src io.ReadCloser, codec Codec) (io.ReadCloser, error) {
	switch codec {
	case CodecWAV:
		return checkWAV(src)
	case CodecVorbis:
		return checkOgg(src)
	case CodecMP3, CodecFLAC, CodecFFmpeg, CodecUnknown:
		return src, nil
	default:
		return src, nil
	}
}

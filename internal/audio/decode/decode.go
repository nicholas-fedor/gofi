// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode/check"
)

// Decoded is an open decoder for one track.
type Decoded struct {
	// Stream yields stereo frames at Format.SampleRate, and closing it closes the source.
	Stream beep.StreamSeekCloser
	// Live carries what a live stream says about itself and has on air, for the player to show, or
	// nil when it says nothing.
	Live *audio.LiveFeed
	// Damaged counts the silent frames decoded so far in place of damaged ones, or is nil for a decoder
	// that does not count them. Decoding runs ahead, so some of them may never play.
	Damaged *atomic.Int64
	// Revision is the revision of the source that gave the stream, which the opener sets, so a play is told from one
	// of a source edited meanwhile.
	Revision int64
	// Format is the stream's native format.
	Format beep.Format
	// Frames is the stream length in frames at Format.SampleRate, or 0 when unknown.
	Frames int
	// Seekable reports whether Stream.Seek can be used.
	Seekable bool
}

// chunkFrames bounds how many frames a stream decoded ahead moves under its lock at a time.
const chunkFrames = 1024

// ErrUnsupportedCodec is returned by [Decode] for a codec gofi cannot decode natively.
var ErrUnsupportedCodec = errors.New("unsupported codec")

// ErrNeedsFFmpeg is returned for a format only ffmpeg decodes when it is not used.
var ErrNeedsFFmpeg = errors.New("this format needs ffmpeg (install it, then run gofi doctor)")

// errInvalidSampleRate is returned by [Decode] when a stream declares no sample rate, or one past
// the highest any audio uses.
var errInvalidSampleRate = errors.New("invalid sample rate")

// DamagedTime returns how much silence has been decoded so far in place of damaged audio.
//
// Returns:
//   - [time.Duration]: the silence, or 0 for a decoder that does not count it.
func (d *Decoded) DamagedTime() time.Duration {
	if d.Damaged == nil {
		return 0
	}

	silent, _ := audio.FrameTime(d.Damaged.Load(), int(d.Format.SampleRate))

	return silent
}

// Duration returns the track length, or 0 when unknown.
//
// Returns:
//   - [time.Duration]: the length, or 0.
func (d *Decoded) Duration() time.Duration {
	length, _ := audio.FrameTime(int64(d.Frames), int(d.Format.SampleRate))

	return length
}

// resume continues a stream that stopped at a change of format, and sets Format to the new one.
//
// Returns:
//   - bool: whether the stream goes on. It is false at the stream's real end, and for a sample rate
//     that gofi cannot play.
func (d *Decoded) resume() bool {
	lossless, ok := d.Stream.(*flacStream)
	if !ok {
		return false
	}

	format, ok := lossless.resume()
	if !ok || !check.PlaysRate(int(format.SampleRate)) {
		return false
	}

	d.Format = format

	return true
}

// Decode opens a decoder for encoded audio.
//
// Decode takes ownership of the source. Closing the returned stream closes the source, which Decode
// closes itself on error. Seeking needs the source to implement [io.Seeker].
//
// Parameters:
//   - ctx: checked before any data is read, and bounds the search of MPEG audio and FLAC for the
//     first frame and their seeks for as long as they play.
//   - src: the encoded audio.
//   - codec: the codec of the audio.
//
// Returns:
//   - *Decoded: the open decoder.
//   - error: the context's end, or why the audio cannot be decoded.
func Decode(ctx context.Context, src io.ReadCloser, codec audio.Codec) (*Decoded, error) {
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

	stream, format, err := decodeWith(ctx, checked, codec)
	if err != nil {
		// Some decoders close the source on error and some do not, so close it again here. A second
		// Close only reports an error that does not matter.
		_ = src.Close()

		return nil, err
	}

	if !check.PlaysRate(int(format.SampleRate)) || format.NumChannels <= 0 {
		_ = stream.Close()

		return nil, fmt.Errorf("decode %s: %w", codec, errInvalidSampleRate)
	}

	dec := &Decoded{
		Stream:   stream,
		Format:   format,
		Frames:   max(stream.Len(), 0),
		Seekable: false, Live: nil, Damaged: nil, Revision: 0,
	}

	if lossless, ok := stream.(*flacStream); ok {
		dec.Damaged = lossless.damaged
	}

	_, isSeeker := src.(io.Seeker)

	dec.Seekable = isSeeker && dec.Frames > 0

	return dec, nil
}

// decodeWith runs the decoder for codec.
//
// Parameters:
//   - ctx: bounds the search of MPEG audio and FLAC for the first frame, and their seeks.
//   - src: the encoded audio.
//   - codec: the codec of the audio.
//
// Returns:
//   - beep.StreamSeekCloser: the decoder.
//   - beep.Format: the decoded audio's rate, channels, and sample size.
//   - error: why the audio cannot be decoded, or that no decoder reads the codec.
//
//nolint:ireturn // Each decoder returns its own concrete type behind this interface.
func decodeWith(ctx context.Context, src io.ReadCloser, codec audio.Codec) (beep.StreamSeekCloser, beep.Format, error) {
	var (
		stream beep.StreamSeekCloser
		format beep.Format
		err    error
	)

	switch codec {
	case audio.CodecMP3, audio.CodecMP2:
		stream, format, err = decodeMP3(ctx, src)
	case audio.CodecFLAC, audio.CodecOggFLAC:
		stream, format, err = decodeFLAC(ctx, src)
	case audio.CodecOgg, audio.CodecVorbis:
		stream, format, err = vorbis.Decode(src)
	case audio.CodecWAV:
		stream, format, err = wav.Decode(src)
	case audio.CodecUnknown:
		return nil, beep.Format{}, fmt.Errorf("decode: %w", ErrUnsupportedCodec)
	default:
		return nil, beep.Format{}, fmt.Errorf("decode: %w", ErrNeedsFFmpeg)
	}

	// The beep decoders prefix their errors with the codec name.
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("decode %w", err)
	}

	return stream, format, nil
}

// checkHeaders checks the headers that a decoder sizes its reads and tables by, before the decoder
// reads them. Those are a WAV file's chunks and an Ogg stream's Vorbis setup headers.
//
// Parameters:
//   - src: the encoded audio.
//   - codec: its codec.
//
// Returns:
//   - [io.ReadCloser]: the audio from its start, whose Close closes the source.
//   - error: the failure of a header a decoder would read unsafely.
func checkHeaders(src io.ReadCloser, codec audio.Codec) (io.ReadCloser, error) {
	switch codec {
	case audio.CodecWAV:
		return check.WAV(src)
	case audio.CodecOgg, audio.CodecVorbis:
		return check.Ogg(src)
	default:
		return src, nil
	}
}

// Native reports whether gofi decodes a codec itself, rather than through ffmpeg.
//
// Parameters:
//   - codec: the codec.
//
// Returns:
//   - bool: whether the codec is MPEG audio, FLAC in its own container or in Ogg, Vorbis in Ogg, or
//     WAV.
func Native(codec audio.Codec) bool {
	switch codec {
	case audio.CodecMP3, audio.CodecMP2, audio.CodecFLAC, audio.CodecOggFLAC, audio.CodecOgg, audio.CodecVorbis,
		audio.CodecWAV:
		return true
	default:
		return false
	}
}

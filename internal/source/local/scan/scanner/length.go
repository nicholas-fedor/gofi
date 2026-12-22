// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// readLength fills in a track's length and closes its file. The length comes from ffmpeg for the
// formats only it reads, from the stream header when it counts the samples, or else from a decoder.
//
// Parameters:
//   - ctx: bounds ffmpeg and the decoder.
//   - file: the open file, closed here.
//   - track: the track so far, with its tags, which gains its length.
//   - format: the stream header.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - local.Track: the track with its length.
//   - error: the read or decode failure.
func readLength(
	ctx context.Context, file trackFile, track *local.Track, format header.Info, ff *ffmpeg.Decoder,
) (local.Track, error) {
	codec, path := audio.CodecForName(track.Path), track.Path

	// ffmpeg reports the length from the file's header, so nothing is decoded.
	if codec != audio.CodecUnknown && !decode.Native(codec) {
		return ffmpegLength(ctx, file, track, ff)
	}

	// A header that counts the stream's samples gives its length without a decoder, which would
	// read every frame of an MP3 to count them.
	if length, ok := headerLength(codec, format); ok {
		track.Duration = length

		err := file.Close()
		if err != nil {
			return local.Track{}, readError(path, err)
		}

		return *track, nil
	}

	_, err := file.Seek(0, io.SeekStart)
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(path, err)
	}

	// Decode takes ownership of file and closes it on error.
	dec, err := decode.Decode(ctx, file, codec)
	if err != nil {
		return local.Track{}, readError(path, err)
	}

	track.Duration = dec.Duration()

	err = dec.Stream.Close()
	if err != nil {
		return local.Track{}, readError(path, err)
	}

	return *track, nil
}

// headerLength returns a track's length from the samples its stream header counts. That header is
// the STREAMINFO block of a FLAC file, or the Xing, Info, or VBRI header of an MP3 one.
//
// The header must be that of the stream the file's name says it holds, the one it would be decoded
// as.
//
// Parameters:
//   - codec: the codec the file's name gives.
//   - format: the stream header.
//
// Returns:
//   - [time.Duration]: the length.
//   - bool: whether the header gave one.
func headerLength(codec audio.Codec, format header.Info) (time.Duration, bool) {
	counted := codec == audio.CodecMP3 || codec == audio.CodecFLAC
	if !counted || !strings.EqualFold(format.Codec, codec.String()) || format.Samples <= 0 || format.SampleRate <= 0 {
		return 0, false
	}

	length, _ := audio.FrameTime(format.Samples, format.SampleRate)

	return length, true
}

// ffmpegLength fills in a track's length from ffmpeg and closes its file.
//
// Parameters:
//   - ctx: bounds ffmpeg.
//   - file: the open file, closed here.
//   - track: the track so far, with its tags, which gains its length.
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - local.Track: the track with its length.
//   - error: [decode.ErrNeedsFFmpeg], or the length failure.
func ffmpegLength(ctx context.Context, file trackFile, track *local.Track, ff *ffmpeg.Decoder) (local.Track, error) {
	err := file.Close()
	if err != nil {
		return local.Track{}, readError(track.Path, err)
	}

	if ff == nil {
		return local.Track{}, readError(track.Path, decode.ErrNeedsFFmpeg)
	}

	track.Duration, err = ff.Length(ctx, track.Path)
	if err != nil {
		return local.Track{}, readError(track.Path, err)
	}

	return *track, nil
}

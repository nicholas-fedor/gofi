// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// readTrack reads the format, tags, and duration of the open file at path, and closes file.
//
// Tags are optional, and so is the format. A file that cannot be decoded is an error, because it
// cannot be played.
//
// Parameters:
//   - ctx: bounds the reads, and ffmpeg for the formats only it reads.
//   - file: the open file, closed here.
//   - path: the file's path.
//   - info: the file's details, for its size and change time.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - local.Track: the track, with no root yet.
//   - error: the read or decode failure.
func readTrack(
	ctx context.Context, file *os.File, path string, info os.FileInfo, ff *ffmpeg.Decoder,
) (local.Track, error) {
	// The probe reads at offsets, so the tag reader below still starts at the beginning.
	format, err := probe(ctx, file)
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(path, err)
	}

	codec := audio.CodecForName(path)
	track := local.Track{
		ModTime:     info.ModTime(),
		Path:        path,
		Root:        "",
		Title:       strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Artist:      "",
		Album:       "",
		AlbumArtist: "",
		FiledArtist: "",
		Genre:       "",
		Codec:       indexCodec(codec),
		StreamCodec: format.Codec,
		ID:          0,
		Size:        info.Size(),
		Duration:    0,
		TrackNo:     0,
		DiscNo:      0,
		Year:        0,
		BitDepth:    format.BitDepth,
		SampleRate:  format.SampleRate,
		Gain:        audio.Gain{},
		SortNames:   catalog.SortNames{Title: "", Artist: "", Album: "", AlbumArtist: ""},
	}

	// Missing or unreadable tags only lose the tags, since tag parsers reject some valid audio.
	meta, err := tags.Read(file)
	if err == nil {
		applyTags(&track, meta)
	}

	return readLength(ctx, file, &track, format, ff)
}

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
	ctx context.Context, file *os.File, track *local.Track, format header.Info, ff *ffmpeg.Decoder,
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
func ffmpegLength(ctx context.Context, file *os.File, track *local.Track, ff *ffmpeg.Decoder) (local.Track, error) {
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

// probe reads how file is encoded from its stream header, without decoding it. A header the probe
// does not recognize is not an error, since the file may still play, but leaves its format unknown.
//
// Parameters:
//   - ctx: checked before the header is read.
//   - file: the open file.
//
// Returns:
//   - header.Info: the format, or the zero Info when the header was not recognized.
//   - error: the read failure, or ctx's error.
func probe(ctx context.Context, file io.ReaderAt) (header.Info, error) {
	format, err := header.Probe(ctx, file)

	switch {
	case errors.Is(err, header.ErrUnrecognized):
		return header.Info{}, nil
	case err != nil:
		return header.Info{}, fmt.Errorf("read format: %w", err)
	default:
		return format, nil
	}
}

// applyTags copies the tags that are set, and the gain data the loudness tags give.
//
// Parameters:
//   - track: the track to fill.
//   - meta: the file's tags.
func applyTags(track *local.Track, meta tag.Metadata) {
	if title := strings.TrimSpace(meta.Title()); title != "" {
		track.Title = title
	}

	track.Artist = strings.TrimSpace(meta.Artist())
	track.Album = strings.TrimSpace(meta.Album())
	track.AlbumArtist = strings.TrimSpace(meta.AlbumArtist())
	track.Genre = strings.TrimSpace(meta.Genre())
	track.Year = meta.Year()
	track.TrackNo, _ = meta.Track()
	track.DiscNo, _ = meta.Disc()
	track.Gain = tags.Gain(meta)
	track.SortNames = tags.SortNames(meta)

	// dhowden/tag parses a number in a Vorbis comment as a plain integer, which turns the common
	// "1/11" form into 0, so the raw comment is parsed then.
	if track.TrackNo == 0 {
		track.TrackNo = leadingNumber(meta.Raw()["tracknumber"])
	}

	if track.DiscNo == 0 {
		track.DiscNo = leadingNumber(meta.Raw()["discnumber"])
	}
}

// leadingNumber parses the number before an optional "/total", or returns 0.
//
// Parameters:
//   - raw: the raw comment, which counts as 0 unless it is text.
//
// Returns:
//   - int: the number, or 0.
func leadingNumber(raw any) int {
	text, ok := raw.(string)
	if !ok {
		return 0
	}

	number, _, _ := strings.Cut(strings.TrimSpace(text), "/")

	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 0 {
		return 0
	}

	return n
}

// readError reports a failure to read the file at path.
//
// Parameters:
//   - path: the file.
//   - err: the failure.
//
// Returns:
//   - error: the failure with the path.
func readError(path string, err error) error {
	return fmt.Errorf("read %s: %w", path, err)
}

// indexCodec returns what the index's codec column keeps for a file's codec. That is the name of
// the codec gofi decodes it with, in lower case. Otherwise it records that ffmpeg decodes the file,
// or that gofi does not know its format.
//
// Parameters:
//   - codec: the codec the file's name gives.
//
// Returns:
//   - string: such as "flac" or "vorbis", [local.IndexFFmpeg], or [local.IndexUnknown].
func indexCodec(codec audio.Codec) string {
	switch {
	case codec == audio.CodecUnknown:
		return local.IndexUnknown
	case decode.Native(codec):
		return strings.ToLower(codec.String())
	default:
		return local.IndexFFmpeg
	}
}

// readFile opens and reads one queued file.
//
// Parameters:
//   - ctx: bounds the read.
//   - dir: the music folder.
//   - queued: the file to read.
//   - ff: measures the files that only ffmpeg decodes, or nil without it.
//
// Returns:
//   - local.Track: the track, with no root yet.
//   - error: why the file cannot be read.
func readFile(ctx context.Context, dir *os.Root, queued job, ff *ffmpeg.Decoder) (local.Track, error) {
	file, err := local.OpenRegularIn(dir, queued.rel)
	if err != nil {
		return local.Track{}, readError(queued.path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(queued.path, err)
	}

	return readTrack(ctx, file, queued.path, info, ff)
}

// refreshFile reads what the index lacks of one unchanged queued file. It reads the file's
// stream header when the index has its tags but lacks its format. It reads the file's loudness
// and sort tags when the index has its other tags but lacks those.
//
// Parameters:
//   - ctx: checked before the header is read.
//   - dir: the folder being scanned.
//   - queued: the file, with what to read of it.
//
// Returns:
//   - local.Track: the track's path, and its format or its gain data and sort names as queued asks, with
//     the other fields unset.
//   - error: the open or read failure, or ctx's error. A header the probe does not recognize is not
//     an error, so the file is recorded as probed with no format. Tags that do not parse are not an
//     error either, so the file is recorded with no gain data or sort names.
func refreshFile(ctx context.Context, dir *os.Root, queued job) (local.Track, error) {
	file, err := local.OpenRegularIn(dir, queued.rel)
	if err != nil {
		return local.Track{}, readError(queued.path, err)
	}

	defer file.Close()

	var track local.Track

	track.Path = queued.path

	if queued.refresh.header {
		format, probeErr := probe(ctx, file)
		if probeErr != nil {
			return local.Track{}, readError(queued.path, probeErr)
		}

		track.StreamCodec = format.Codec
		track.BitDepth = format.BitDepth
		track.SampleRate = format.SampleRate
	}

	if queued.refresh.tags {
		meta, tagErr := tags.Read(file)
		if tagErr == nil {
			track.Gain = tags.Gain(meta)
			track.SortNames = tags.SortNames(meta)
		}
	}

	return track, nil
}

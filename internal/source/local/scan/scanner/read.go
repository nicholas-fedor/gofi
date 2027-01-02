// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// trackFile is an open audio file. Its header is read at offsets, and its tags and samples in order.
type trackFile interface {
	io.ReadSeekCloser
	io.ReaderAt
}

// readTrack reads the format, tags, and duration of the open file at path, and closes file.
//
// Tags are optional, and so is the format. A file whose tags cannot be read fails, because a later
// read may find them. A file that cannot be decoded fails, because it cannot be played.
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
	ctx context.Context, file trackFile, path string, info os.FileInfo, ff *ffmpeg.Decoder,
) (local.Track, error) {
	// The probe reads at offsets, so the tag reader below still starts at the beginning.
	format, err := probe(ctx, file)
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(path, err)
	}

	found, err := tags.Read(ctx, file)
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(path, err)
	}

	codec, err := fileCodec(file, path)
	if err != nil {
		_ = file.Close()

		return local.Track{}, readError(path, err)
	}

	var track local.Track

	track.Path = path
	track.ModTime, track.Size = info.ModTime(), info.Size()
	track.Codec = indexCodec(codec)

	setFormat(&track, format)
	setTags(&track, &found)

	return readLength(ctx, file, &track, codec, format, ff)
}

// fileCodec returns the codec that a file plays as. An Ogg name says only that the file is Ogg. The codec
// then comes from the file's first bytes, as it does in playback.
//
// Parameters:
//   - file: the open file.
//   - path: the file's path.
//
// Returns:
//   - audio.Codec: the codec, which stays [audio.CodecOgg] when the file's start names none.
//   - error: the read failure.
func fileCodec(file io.ReaderAt, path string) (audio.Codec, error) {
	codec := audio.CodecForName(path)
	if codec != audio.CodecOgg {
		return codec, nil
	}

	head := make([]byte, 0, header.SniffSize)

	read, err := file.ReadAt(head[:cap(head)], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return audio.CodecUnknown, fmt.Errorf("read codec: %w", err)
	}

	return cmp.Or(header.Sniff(head[:read]), codec), nil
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
//   - codec: the file's codec.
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
// stream header when the index lacks its format, and its tags when the index lacks some of them.
//
// Parameters:
//   - ctx: bounds the reads.
//   - dir: the folder being scanned.
//   - queued: the file, with what to read of it.
//
// Returns:
//   - local.Track: the track's path, and its format or its tags as queued asks, with the other fields
//     unset.
//   - error: the open or read failure, or ctx's error. A header the probe does not recognize is not
//     an error, so the file is recorded as probed with no format. Missing or malformed tags are not
//     an error either, so the file is recorded without them.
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

		setFormat(&track, format)
	}

	if queued.refresh.tags {
		found, tagErr := tags.Read(ctx, file)
		if tagErr != nil {
			return local.Track{}, readError(queued.path, tagErr)
		}

		setTags(&track, &found)
	}

	return track, nil
}

// setFormat records what a file's stream header says in its track.
//
// Parameters:
//   - track: the track.
//   - format: the format.
func setFormat(track *local.Track, format header.Info) {
	track.StreamCodec, track.BitDepth, track.SampleRate = format.Codec, format.BitDepth, format.SampleRate
}

// setTags records a file's tags in its track. A file without a title has its name for one.
//
// Parameters:
//   - track: the track, with its path.
//   - found: the tags.
func setTags(track *local.Track, found *tags.Tags) {
	name := filepath.Base(track.Path)

	track.Title = cmp.Or(found.Title, strings.TrimSuffix(name, filepath.Ext(name)))
	track.Artist, track.Album, track.AlbumArtist = found.Artist, found.Album, found.AlbumArtist
	track.Genre, track.Year = found.Genre, found.Year
	track.TrackNo, track.DiscNo = found.Track, found.Disc
	track.Gain, track.SortNames = found.Gain, found.SortNames
}

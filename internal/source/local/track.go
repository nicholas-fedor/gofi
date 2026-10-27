// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"cmp"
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

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Track is an indexed local file.
type Track struct {
	// ModTime is when the file last changed.
	ModTime time.Time
	// Path is the file's path, which identifies the track.
	Path string
	// Root is the library folder the file was found under.
	Root string
	// Title is the title tag, or the file name without its extension.
	Title string
	// Artist is the track artist tag.
	Artist string
	// Album is the album title tag.
	Album string
	// AlbumArtist is the album artist tag.
	AlbumArtist string
	// Genre is the genre tag.
	Genre string
	// Codec names the decoder that plays the file, such as flac, or ffmpeg for the formats only
	// ffmpeg decodes.
	Codec string
	// StreamCodec names the codec the file's stream header declares, in upper case, such as ALAC,
	// or "" when the header was not recognized.
	StreamCodec string
	// ID is the index's row ID.
	ID int64
	// Size is the file's size in bytes.
	Size int64
	// Duration is the track's length.
	Duration time.Duration
	// TrackNo is the track number tag, or 0.
	TrackNo int
	// DiscNo is the disc number tag, or 0.
	DiscNo int
	// Year is the release year tag, or 0.
	Year int
	// BitDepth is the number of bits per sample the header declares, or 0 when it gives none.
	BitDepth int
	// SampleRate is the number of samples per second the header declares, or 0 when unknown.
	SampleRate int
	// Gain is the ReplayGain data the tags give, with the values they do not give flagged.
	Gain media.Gain
}

// What the index's codec column keeps beside the names of the codecs gofi decodes itself.
const (
	// indexFFmpeg is a file ffmpeg decodes.
	indexFFmpeg = "ffmpeg"
	// indexUnknown is a file of a format gofi does not know.
	indexUnknown = "unknown"
)

// AlbumRef returns the ref of the album the catalog groups the track under, which
// [Catalog.AlbumTracks] and [Catalog.Art] take: its album artist, or its artist when that tag is
// empty, and its album title.
//
// Returns:
//   - string: the ref, or "" for a track without an album title, which belongs to no album.
func (t *Track) AlbumRef() string {
	if t.Album == "" {
		return ""
	}

	return albumRef(cmp.Or(t.AlbumArtist, t.Artist), t.Album)
}

// Format returns how the track's file is encoded, for display. The codec is the one its stream
// header declares, or a name from its decoder or extension when the header was not recognized.
//
// Returns:
//   - media.Format: the format, with the bit depth and sample rate at 0 when unknown.
func (t *Track) Format() media.Format {
	codec := t.StreamCodec
	if codec == "" {
		codec = codecName(t)
	}

	return media.Format{Codec: codec, BitDepth: t.BitDepth, SampleRate: t.SampleRate, Bitrate: 0}
}

// Item returns the queue item that plays the track's file from its path, with the track's
// display metadata, the ref of its album and its ReplayGain data.
//
// Returns:
//   - playback.Item: the item.
func (t *Track) Item() playback.Item {
	item := Item(t.Path)

	item.Title = t.Title
	item.Artist = t.Artist
	item.Album = t.Album
	item.AlbumRef = t.AlbumRef()
	item.Year = t.Year
	item.Duration = t.Duration
	item.Format = t.Format()
	item.Gain = t.Gain

	return item
}

// readTrack reads the format, tags and duration of the open file at path. It closes file.
//
// Tags are optional, and so is the format. A file that cannot be decoded is an error, because
// it cannot be played.
//
// Parameters:
//   - ctx: bounds the reads, and ffmpeg for the formats only it reads.
//   - file: the open file, closed here.
//   - path: the file's path.
//   - info: the file's details, for its size and change time.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - Track: the track, with no root yet.
//   - error: the read or decode failure.
func readTrack(ctx context.Context, file *os.File, path string, info os.FileInfo, ff *ffmpeg.Decoder) (Track, error) {
	// The probe reads at offsets, so the tag reader below still starts at the beginning.
	format, err := probe(ctx, file)
	if err != nil {
		_ = file.Close()

		return Track{}, readError(path, err)
	}

	codec := codecs.ForName(path)
	track := Track{
		ModTime:     info.ModTime(),
		Path:        path,
		Root:        "",
		Title:       strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Artist:      "",
		Album:       "",
		AlbumArtist: "",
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
		Gain:        media.Gain{},
	}

	// Missing or unreadable tags only lose the tags. Tag parsers reject some valid audio.
	meta, err := readTags(file)
	if err == nil {
		applyTags(&track, meta)
	}

	return readLength(ctx, file, &track, format, ff)
}

// readLength fills in a track's length and closes its file: from ffmpeg for the formats only it
// reads, from the stream header when it counts the samples, or else from a decoder.
//
// Parameters:
//   - ctx: bounds ffmpeg and the decoder.
//   - file: the open file, closed here.
//   - track: the track so far, with its tags, which gains its length.
//   - format: the stream header.
//   - ff: ffmpeg, or nil when it is not used.
//
// Returns:
//   - Track: the track with its length.
//   - error: the read or decode failure.
func readLength(
	ctx context.Context, file *os.File, track *Track, format header.Info, ff *ffmpeg.Decoder,
) (Track, error) {
	codec, path := codecs.ForName(track.Path), track.Path

	// ffmpeg reports the length from the file's header, so nothing is decoded.
	if codec != media.CodecUnknown && !decode.Native(codec) {
		return ffmpegLength(ctx, file, track, ff)
	}

	// A header that counts the stream's samples gives its length without a decoder, which
	// would read every frame of an MP3 to count them.
	if length, ok := headerLength(codec, format); ok {
		track.Duration = length

		err := file.Close()
		if err != nil {
			return Track{}, readError(path, err)
		}

		return *track, nil
	}

	_, err := file.Seek(0, io.SeekStart)
	if err != nil {
		_ = file.Close()

		return Track{}, readError(path, err)
	}

	// Decode takes ownership of file and closes it on error.
	dec, err := decode.Decode(ctx, file, codec)
	if err != nil {
		return Track{}, readError(path, err)
	}

	track.Duration = dec.Duration()

	err = dec.Stream.Close()
	if err != nil {
		return Track{}, readError(path, err)
	}

	return *track, nil
}

// headerLength returns a track's length from the samples its stream header counts: the
// STREAMINFO block of a FLAC file, or the Xing, Info or VBRI header of an MP3 one. The header
// must be the stream the file's name says it holds, the one it would be decoded as.
//
// Parameters:
//   - codec: the codec the file's name gives.
//   - format: the stream header.
//
// Returns:
//   - [time.Duration]: the length.
//   - bool: whether the header gave one.
func headerLength(codec media.Codec, format header.Info) (time.Duration, bool) {
	counted := codec == media.CodecMP3 || codec == media.CodecFLAC
	if !counted || !strings.EqualFold(format.Codec, codec.String()) || format.Samples <= 0 || format.SampleRate <= 0 {
		return 0, false
	}

	rate := int64(format.SampleRate)

	// Whole seconds first, so a long stream's samples never overflow the nanoseconds.
	whole := time.Duration(format.Samples/rate) * time.Second
	rest := time.Duration(format.Samples%rate) * time.Second / time.Duration(rate)

	return whole + rest, true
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
//   - Track: the track with its length.
//   - error: [decode.ErrNeedsFFmpeg], or the length failure.
func ffmpegLength(ctx context.Context, file *os.File, track *Track, ff *ffmpeg.Decoder) (Track, error) {
	err := file.Close()
	if err != nil {
		return Track{}, readError(track.Path, err)
	}

	if ff == nil {
		return Track{}, readError(track.Path, decode.ErrNeedsFFmpeg)
	}

	track.Duration, err = ff.Length(ctx, track.Path)
	if err != nil {
		return Track{}, readError(track.Path, err)
	}

	return *track, nil
}

// probe reads how file is encoded from its stream header, without decoding it. A header the
// probe does not recognize is not an error: the file may still play, and its format is unknown.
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
func applyTags(track *Track, meta tag.Metadata) {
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
	track.Gain = readGain(meta)

	// dhowden/tag reads Vorbis comments with a plain Atoi, so the common "1/11" form comes back
	// as 0. Parse the raw comment in that case.
	if track.TrackNo == 0 {
		track.TrackNo = leadingNumber(meta.Raw()["tracknumber"])
	}

	if track.DiscNo == 0 {
		track.DiscNo = leadingNumber(meta.Raw()["discnumber"])
	}
}

// leadingNumber parses the number before an optional "/total", or returns 0.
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
func readError(path string, err error) error {
	return fmt.Errorf("read %s: %w", path, err)
}

// indexCodec returns what the index's codec column keeps for a file's codec: the name of the
// codec gofi decodes it with, in lower case, or that ffmpeg decodes it, or that gofi does not
// know its format.
//
// Parameters:
//   - codec: the codec the file's name gives.
//
// Returns:
//   - string: such as flac or vorbis, [indexFFmpeg] or [indexUnknown].
func indexCodec(codec media.Codec) string {
	switch {
	case codec == media.CodecUnknown:
		return indexUnknown
	case decode.Native(codec):
		return strings.ToLower(codec.String())
	default:
		return indexFFmpeg
	}
}

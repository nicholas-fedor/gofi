// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Track is an indexed local file or remote song.
type Track struct {
	ModTime time.Time
	Path    string
	Root    string
	// Ref is the song's ID on its server, or "" for a local file.
	Ref         string
	Title       string
	Artist      string
	Album       string
	AlbumArtist string
	Genre       string
	Codec       string
	ID          int64
	// SourceID is the remote source the track comes from, or 0 for a local file.
	SourceID int64
	Size     int64
	Duration time.Duration
	TrackNo  int
	DiscNo   int
	Year     int
}

// readTrack reads the tags and duration of the open file at path. It closes file.
//
// Tags are optional. A file that cannot be decoded is an error, because it cannot be played.
func readTrack(ctx context.Context, file *os.File, path string, info os.FileInfo, ff *audio.FFmpeg) (Track, error) {
	codec := audio.CodecForName(path)
	track := Track{
		ModTime:     info.ModTime(),
		Path:        path,
		Root:        "",
		Ref:         "",
		Title:       strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Artist:      "",
		Album:       "",
		AlbumArtist: "",
		Genre:       "",
		Codec:       codec.String(),
		ID:          0,
		SourceID:    0,
		Size:        info.Size(),
		Duration:    0,
		TrackNo:     0,
		DiscNo:      0,
		Year:        0,
	}

	// Missing or unreadable tags only lose the tags. Tag parsers reject some valid audio.
	meta, err := tag.ReadFrom(file)
	if err == nil {
		applyTags(&track, meta)
	}

	// ffmpeg reports the length from the file's header, so nothing is decoded.
	if codec == audio.CodecFFmpeg {
		return ffmpegLength(ctx, file, track, ff)
	}

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		_ = file.Close()

		return Track{}, readError(path, err)
	}

	// Decode takes ownership of file and closes it on error.
	dec, err := audio.Decode(ctx, file, codec)
	if err != nil {
		return Track{}, readError(path, err)
	}

	track.Duration = dec.Duration()

	err = dec.Stream.Close()
	if err != nil {
		return Track{}, readError(path, err)
	}

	return track, nil
}

// ffmpegLength fills in a track's length from ffmpeg and closes its file.
//
// Parameters:
//   - ctx: bounds ffmpeg.
//   - file: the open file, closed here.
//   - track: the track so far, with its tags.
//   - ff: ffmpeg, or nil when it is not installed.
//
// Returns:
//   - Track: the track with its length.
//   - error: [audio.ErrNeedsFFmpeg], or the length failure.
func ffmpegLength(ctx context.Context, file *os.File, track Track, ff *audio.FFmpeg) (Track, error) {
	err := file.Close()
	if err != nil {
		return Track{}, readError(track.Path, err)
	}

	if ff == nil {
		return Track{}, readError(track.Path, audio.ErrNeedsFFmpeg)
	}

	track.Duration, err = ff.Length(ctx, track.Path)
	if err != nil {
		return Track{}, readError(track.Path, err)
	}

	return track, nil
}

// applyTags copies the tags that are set.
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

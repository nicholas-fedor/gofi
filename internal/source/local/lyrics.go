// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// maxSidecar is the most of a sidecar LRC file a fetch reads, far above the few kilobytes lyrics
// files run to.
const maxSidecar = 1 << 20

// Lyrics returns the lyrics of a local track, from a sidecar LRC file or the file's tags.
//
// The sidecar lies beside the track with the same name and the extension .lrc, such as Roads.lrc
// for Roads.flac. The tags hold lyrics in an ID3v2 USLT frame, a Vorbis LYRICS comment, or an MP4
// ©lyr atom, as plain text or LRC text.
//
// Synced lyrics come first, from the sidecar and then the tags, and then plain lyrics in the same
// order. ID3v2 SYLT frames are not read. A track that cannot be read gets its sidecar's lyrics.
//
// Parameters:
//   - ctx: checked before the files are read, and bounds the reads of the tags.
//   - track: the track, whose Ref is the file's absolute path.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics for a track with neither a sidecar nor lyrics
//     in its tags.
//   - error: an error for a Ref that is not an absolute path, the failure to read the sidecar, or
//     the failure to open or read a track whose sidecar has no lyrics.
func Lyrics(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error) {
	err := ctx.Err()
	if err != nil {
		return catalog.Lyrics{}, fmt.Errorf("lyrics: %w", err)
	}

	if !filepath.IsAbs(track.Ref) {
		return catalog.Lyrics{}, fmt.Errorf("lyrics of %q: %w", track.Ref, errRelativePath)
	}

	sidecar, err := sidecarLyrics(track.Ref)
	if err != nil {
		return catalog.Lyrics{}, err
	}

	if sidecar.Synced {
		return sidecar, nil
	}

	tagged, err := taggedLyrics(ctx, track.Ref)
	if tagged.Synced || len(sidecar.Lines) == 0 {
		return tagged, err
	}

	return sidecar, nil
}

// sidecarLyrics reads the LRC file beside a track, up to 1 MiB of it.
//
// Parameters:
//   - path: the track's file.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics when the track has no sidecar.
//   - error: the failure to open or read a sidecar that is there.
func sidecarLyrics(path string) (catalog.Lyrics, error) {
	sidecar := strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"

	file, err := OpenRegular(sidecar)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return catalog.Lyrics{}, nil
	case err != nil:
		return catalog.Lyrics{}, fmt.Errorf("lyrics file: %w", err)
	default:
	}

	defer func() { _ = file.Close() }()

	text, err := io.ReadAll(io.LimitReader(file, maxSidecar))
	if err != nil {
		return catalog.Lyrics{}, fmt.Errorf("read lyrics file: %w", err)
	}

	return catalog.ParseLyrics(string(text)), nil
}

// taggedLyrics reads the lyrics in a track's tags. Missing or malformed tags hold none.
//
// Parameters:
//   - ctx: bounds the reads.
//   - path: the track's file.
//
// Returns:
//   - catalog.Lyrics: the lyrics, or the zero Lyrics when the tags hold none.
//   - error: ctx's error, or the failure to open or read the track.
func taggedLyrics(ctx context.Context, path string) (catalog.Lyrics, error) {
	file, err := OpenRegular(path)
	if err != nil {
		return catalog.Lyrics{}, fmt.Errorf("lyrics: %w", err)
	}

	defer func() { _ = file.Close() }()

	found, err := tags.Read(ctx, file)
	if err != nil {
		return catalog.Lyrics{}, fmt.Errorf("lyrics: %w", err)
	}

	return catalog.ParseLyrics(found.Lyrics), nil
}

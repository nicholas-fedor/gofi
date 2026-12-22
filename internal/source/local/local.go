// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Source opens local files, by absolute paths as references.
type Source struct{}

var (
	// errRelativePath is returned for a reference that is not an absolute path.
	errRelativePath = errors.New("path is not absolute")
	// errNotRegular is returned for a path that is not a regular file.
	errNotRegular = errors.New("not a regular file")
)

var _ source.Source = (*Source)(nil)

// File returns the file a track of the local files plays from, the track's Ref.
//
// Parameters:
//   - ref: the track's Ref.
//
// Returns:
//   - string: the file's absolute path.
func File(ref string) string {
	return ref
}

// FileTrack returns the track that plays the file at path, titled with the file's name.
//
// Parameters:
//   - path: the file's absolute path, the track's Ref.
//
// Returns:
//   - catalog.Track: the track, with no other metadata.
func FileTrack(path string) catalog.Track {
	return catalog.Track{
		Source:    source.LocalKey,
		Ref:       path,
		Title:     filepath.Base(path),
		Artist:    "",
		ArtistRef: "",
		Album:     "",
		AlbumRef:  "",
		Genre:     "",
		Format:    audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Gain:      audio.Gain{},
		Year:      0,
		Disc:      0,
		Number:    0,
		Duration:  0,
	}
}

// Open opens the file at ref.
//
// Parameters:
//   - ctx: checked before the file is opened.
//   - ref: the file's absolute path.
//
// Returns:
//   - *audio.Stream: the stream, which the caller closes.
//   - error: why the path is refused or the file does not open.
func (*Source) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	if !filepath.IsAbs(ref) {
		return nil, fmt.Errorf("open %q: %w", ref, errRelativePath)
	}

	file, err := OpenRegular(ref)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	return &audio.Stream{
		Body: file, Redial: nil, Live: nil, Codec: audio.CodecForName(ref), Path: ref, Start: 0, Length: 0,
	}, nil
}

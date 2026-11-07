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
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Source opens local files. References are absolute paths.
type Source struct{}

var (
	// ErrRelativePath is returned for a reference that is not an absolute path.
	ErrRelativePath = errors.New("path is not absolute")
	// ErrNotRegular is returned for a path that is not a regular file.
	ErrNotRegular = errors.New("not a regular file")
)

var _ source.Source = (*Source)(nil)

// Item returns a queue item for the file at path, which must be absolute.
func Item(path string) playback.Item {
	return playback.Item{
		Source:   source.LocalKey,
		Ref:      path,
		Title:    filepath.Base(path),
		Artist:   "",
		Album:    "",
		AlbumRef: "", Genre: "",
		From:       catalog.Origin{Source: "", Ref: ""},
		Format:     audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Gain:       audio.Gain{},
		Year:       0,
		Disc:       0,
		Number:     0,
		TrackCount: 0,
		Duration:   0,
	}
}

// Open opens the file at ref.
func (*Source) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	if !filepath.IsAbs(ref) {
		return nil, fmt.Errorf("open %q: %w", ref, ErrRelativePath)
	}

	file, err := openRegular(ref)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	return &audio.Stream{
		Body: file, Redial: nil, Live: nil, Codec: audio.CodecForName(ref), Path: ref, Start: 0, Length: 0,
	}, nil
}

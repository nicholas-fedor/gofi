// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/local/tags"
)

// The catalog fetches the cover art of the local albums.
var _ source.ArtFetcher = (*Catalog)(nil)

// Art returns the cover of a local album. That is the picture embedded in the tags of its first
// track, in disc and track order. Without one, it is an image named cover, folder or front in
// that track's folder, in any case and in that order of preference. A folder image is returned
// as an open file, which the caller closes.
//
// Parameters:
//   - ctx: bounds the index query. The local files are read after it, without waiting.
//   - album: the album's ref, as [Catalog.Albums] returns it.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the image's media type, from the tag or the file's extension, or "" when unknown.
//   - error: [source.ErrNoArt] when the album has no cover or is not in the index, an error
//     for a malformed ref, or the query or open failure.
func (c *Catalog) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	tracks, err := c.AlbumTracks(ctx, album)
	if err != nil {
		return nil, "", err
	}

	if len(tracks) == 0 {
		return nil, "", fmt.Errorf("album cover: %w: the album has no tracks", source.ErrNoArt)
	}

	first := tracks[0].Ref

	if data, mediaType, ok := embeddedCover(first); ok {
		return io.NopCloser(bytes.NewReader(data)), mediaType, nil
	}

	path, ok := folderCover(filepath.Dir(first))
	if !ok {
		return nil, "", fmt.Errorf("album cover: %w", source.ErrNoArt)
	}

	file, err := local.OpenRegular(path)
	if err != nil {
		return nil, "", fmt.Errorf("album cover: %w", err)
	}

	return file, imageTypes()[strings.ToLower(filepath.Ext(path))], nil
}

// coverNames returns the names, without their extension, of the images in an album's folder
// that hold its cover, the most preferred first.
//
// Returns:
//   - []string: the names, in lower case.
func coverNames() []string {
	return []string{"cover", "folder", "front"}
}

// imageTypes returns the media type of each image file extension a folder cover may have.
//
// Returns:
//   - map[string]string: the media type of each extension, which is in lower case with its dot.
func imageTypes() map[string]string {
	return map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".webp": "image/webp",
		".gif":  "image/gif",
	}
}

// embeddedCover reads the picture in a track's tags. A file that cannot be opened or whose tags
// cannot be read has none, because the folder may still contain a cover.
//
// Parameters:
//   - path: the track's file.
//
// Returns:
//   - []byte: the picture.
//   - string: its media type, from the tag or its extension, or "" when the tag names neither.
//   - bool: whether the tags include a picture.
func embeddedCover(path string) ([]byte, string, bool) {
	file, err := local.OpenRegular(path)
	if err != nil {
		return nil, "", false
	}

	defer func() { _ = file.Close() }()

	meta, err := tags.Read(file)
	if err != nil {
		return nil, "", false
	}

	picture := meta.Picture()
	if picture == nil || len(picture.Data) == 0 {
		return nil, "", false
	}

	mediaType := picture.MIMEType
	if mediaType == "" {
		mediaType = imageTypes()["."+strings.ToLower(picture.Ext)]
	}

	return picture.Data, mediaType, true
}

// folderCover finds the cover image in an album's folder. That is a regular file named cover,
// folder or front, in any case, with an image extension. It prefers cover, then folder, then
// front, and then the file names in order.
//
// Parameters:
//   - dir: the album's folder.
//
// Returns:
//   - string: the image's path.
//   - bool: whether the folder holds one, false also when it cannot be read.
func folderCover(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}

	names, types := coverNames(), imageTypes()
	best, bestRank := "", len(names)

	for _, entry := range entries {
		name := entry.Name()
		ext := filepath.Ext(name)

		if _, ok := types[strings.ToLower(ext)]; !ok || !entry.Type().IsRegular() {
			continue
		}

		// The entries are sorted by name. Of the files with the same rank, the first is kept.
		rank := slices.Index(names, strings.ToLower(strings.TrimSuffix(name, ext)))
		if rank >= 0 && rank < bestRank {
			best, bestRank = name, rank
		}
	}

	if best == "" {
		return "", false
	}

	return filepath.Join(dir, best), true
}

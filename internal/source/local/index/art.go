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

// maxArtTracks is how many of an album's tracks Art looks at for a cover. Opening a file for each
// track is slow on a network share.
const maxArtTracks = 25

// The catalog fetches the cover art of the local albums.
var _ source.ArtFetcher = (*Catalog)(nil)

// Art returns the cover of a local album.
//
// It looks at the album's first 25 tracks, in disc and track order, until one has a cover. That is
// the picture embedded in the track's tags. Without one, it is an image named cover, folder, or
// front in the track's folder, in any case and in that order of preference. A folder image is
// returned as an open file, which the caller closes.
//
// Parameters:
//   - ctx: bounds the index query and the search through the tracks.
//   - album: the album's ref.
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

	// The folder is read once for the tracks in a row that share it.
	folder := ""

	for _, track := range tracks[:min(len(tracks), maxArtTracks)] {
		err = ctx.Err()
		if err != nil {
			return nil, "", fmt.Errorf("album cover: %w", err)
		}

		if data, mediaType, ok := embeddedCover(track.Ref); ok {
			return io.NopCloser(bytes.NewReader(data)), mediaType, nil
		}

		if filepath.Dir(track.Ref) == folder {
			continue
		}

		folder = filepath.Dir(track.Ref)

		if path, ok := folderCover(folder); ok {
			return openCover(path)
		}
	}

	return nil, "", fmt.Errorf("album cover: %w", source.ErrNoArt)
}

// openCover opens a folder's cover image.
//
// Parameters:
//   - path: the image's path.
//
// Returns:
//   - [io.ReadCloser]: the open file, which the caller closes.
//   - string: the media type of the file's extension.
//   - error: the open failure.
func openCover(path string) (io.ReadCloser, string, error) {
	file, err := local.OpenRegular(path)
	if err != nil {
		return nil, "", fmt.Errorf("album cover: %w", err)
	}

	return file, imageTypes()[strings.ToLower(filepath.Ext(path))], nil
}

// coverNames returns the names, without their extension, of the images in an album's folder that
// hold its cover, the most preferred first.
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
// folder, or front, in any case, with an image extension. It prefers cover, then folder, then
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

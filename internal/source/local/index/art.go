// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"bytes"
	"cmp"
	"context"
	"errors"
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
// A track or folder that cannot be read may have a cover, so an album without another one fails with
// the reason.
//
// Parameters:
//   - ctx: bounds the index query and the search through the tracks.
//   - album: the album's ref.
//
// Returns:
//   - [io.ReadCloser]: the image.
//   - string: the image's media type, from the tag or the file's extension, or "" when unknown.
//   - error: [source.ErrNoArt] when the album has no cover or is not in the index, an error
//     for a malformed ref, or the failure of the query or of reading the files.
func (c *Catalog) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	tracks, err := c.AlbumTracks(ctx, album)
	if err != nil {
		return nil, "", err
	}

	var (
		// folder is read once for the tracks in a row that share it.
		folder string
		// unread is the first failure to read a track or a folder.
		unread error
	)

	for _, track := range tracks[:min(len(tracks), maxArtTracks)] {
		err = ctx.Err()
		if err != nil {
			return nil, "", fmt.Errorf("album cover: %w", err)
		}

		data, mediaType, readErr := embeddedCover(track.Ref)
		if len(data) > 0 {
			return io.NopCloser(bytes.NewReader(data)), mediaType, nil
		}

		unread = cmp.Or(unread, readErr)

		if filepath.Dir(track.Ref) == folder {
			continue
		}

		folder = filepath.Dir(track.Ref)

		path, readErr := folderCover(folder)
		if path != "" {
			return openCover(path)
		}

		unread = cmp.Or(unread, readErr)
	}

	return nil, "", fmt.Errorf("album cover: %w", cmp.Or(unread, source.ErrNoArt))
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

// embeddedCover reads the picture in a track's tags. A file whose tags are missing or malformed has
// none.
//
// Parameters:
//   - path: the track's file.
//
// Returns:
//   - []byte: the picture, or nil for none.
//   - string: its media type, from the tag or its extension, or "" when the tag names neither.
//   - error: the failure to open or read the file.
func embeddedCover(path string) ([]byte, string, error) {
	file, err := local.OpenRegular(path)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // Art says what it read.
	}

	defer func() { _ = file.Close() }()

	meta, err := tags.Read(file)
	if errors.Is(err, tags.ErrUnreadable) {
		return nil, "", err //nolint:wrapcheck // Art says what it read.
	}

	if err != nil {
		return nil, "", nil
	}

	picture := meta.Picture()
	if picture == nil || len(picture.Data) == 0 {
		return nil, "", nil
	}

	mediaType := picture.MIMEType
	if mediaType == "" {
		mediaType = imageTypes()["."+strings.ToLower(picture.Ext)]
	}

	return picture.Data, mediaType, nil
}

// folderCover finds the cover image in an album's folder. That is a regular file named cover,
// folder, or front, in any case, with an image extension. It prefers cover, then folder, then
// front, and then the file names in order.
//
// Parameters:
//   - dir: the album's folder.
//
// Returns:
//   - string: the image's path, or "" for none.
//   - error: the failure to read the folder.
func folderCover(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err //nolint:wrapcheck // Art says what it read.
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
		return "", nil
	}

	return filepath.Join(dir, best), nil
}

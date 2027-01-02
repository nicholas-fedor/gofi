// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// cachedFile is one file of the cache.
type cachedFile struct {
	// modified is when the file was last written or used.
	modified time.Time
	// path is the file's path.
	path string
	// size is the file's size in bytes.
	size int64
}

// The cache's files.
const (
	// pngExt ends the name of a kept cover.
	pngExt = ".png"
	// missExt ends the name of the empty marker of an album without a cover, whose change time is
	// when the source said so.
	missExt = ".none"
	// tempPrefix starts the name of a file being written, which is renamed into place.
	tempPrefix = ".tmp-"
	// staleTemp is how old a file being written must be before eviction removes it.
	staleTemp = time.Hour
	// dirMode makes the cache directory readable by the owner only.
	//
	// Each cover is written through [os.CreateTemp], which makes it 0600. The covers are not
	// secret, but which ones are cached shows what the user listens to. The desktop's media
	// controls that open a cover's file run as the same user.
	dirMode = 0o700
)

// fileName names the cache files of an album's cover for one picture by a hash of the picture's
// size, the source's origin, and the album's ref.
//
// A file name then contains no ref. The size goes first, so a cover kept for one picture is never
// taken for the cover of another. The length of the origin goes next, so no two pairs hash alike.
//
// The files of a source edited to another server get other names than the ones from before, because the two
// servers may give different albums the same ref. Eviction removes the older ones.
//
// Parameters:
//   - size: the picture the cover is kept for, in pixels, or the zero point for the whole cover.
//   - from: the source's origin.
//   - album: the album's Ref.
//
// Returns:
//   - string: the name, in hexadecimal, without an extension.
func fileName(size image.Point, from source.Origin, album string) string {
	// The whole cover is named by its longer side at most. A picture's name is a zero and its two
	// sides, neither of which is zero.
	data := binary.AppendUvarint(nil, source.ArtSize)

	if size != (image.Point{}) {
		data = binary.AppendUvarint(data[:0], 0)
		data = binary.AppendUvarint(data, uint64(size.X)) //nolint:gosec // A side is between 1 and 600.
		data = binary.AppendUvarint(data, uint64(size.Y)) //nolint:gosec // A side is between 1 and 600.
	}

	// A source at revision 0 goes by its key alone. No key contains a #.
	origin := from.Key
	if from.Revision != 0 {
		origin += "#" + strconv.FormatInt(from.Revision, 10)
	}

	data = binary.AppendUvarint(data, uint64(len(origin)))

	data = append(data, origin...)
	data = append(data, album...)

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// Path returns the file of an album's whole cover once the cache has stored it, for a caller such
// as a desktop's media controls to show.
//
// It reads nothing and changes nothing, so it neither fetches the cover nor marks it as used.
// Eviction may remove the file after it returns.
//
// Parameters:
//   - from: the origin of the album's source.
//   - album: the album's Ref in its source.
//
// Returns:
//   - string: the path of the cover, a PNG image.
//   - bool: whether the cache keeps the cover now.
func (c *Cache) Path(from source.Origin, album string) (string, bool) {
	path := filepath.Join(c.dir, fileName(image.Point{}, from, album)+pngExt)

	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}

	return path, true
}

// lookup returns the kept cover, which is the cache's answer for it. It marks it as used, or the
// album's marker while it is fresh. A kept cover that does not decode and a stale marker are
// removed, so the cover is fetched again.
//
// Parameters:
//   - name: the cache file name.
//
// Returns:
//   - [image.Image]: the kept cover.
//   - error: [source.ErrNoArt] for an album remembered as having no cover, or a failure when the
//     cover is not cached.
func (c *Cache) lookup(name string) (image.Image, error) {
	data, err := c.read(name)
	if err != nil {
		return nil, err
	}

	img, err := decodeImage(data, source.ArtLimit)
	if err != nil {
		_ = os.Remove(filepath.Join(c.dir, name+pngExt))

		return nil, c.missing(name)
	}

	return img, nil
}

// read returns the PNG file the cache keeps of a cover or else what the album's marker says, and
// marks the file as used.
//
// Parameters:
//   - name: the cache file name.
//
// Returns:
//   - []byte: the kept file.
//   - error: [source.ErrNoArt] for an album remembered as having no cover, or a failure when the
//     cover is not cached.
func (c *Cache) read(name string) ([]byte, error) {
	path := filepath.Join(c.dir, name+pngExt)

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, c.missing(name)
	}

	touch(path)

	return data, nil
}

// missing returns why the cache stores no cover under a name. A fresh marker says the album has
// none. A stale marker is removed, so the cover is fetched again.
//
// Parameters:
//   - name: the cache file name.
//
// Returns:
//   - error: [source.ErrNoArt] for an album remembered as having no cover, or a failure when the
//     cover is not cached.
func (c *Cache) missing(name string) error {
	marker := filepath.Join(c.dir, name+missExt)

	info, err := os.Stat(marker)
	if err != nil {
		return errNotCached
	}

	if time.Since(info.ModTime()) < c.missTTL {
		return fmt.Errorf("cached cover: %w", source.ErrNoArt)
	}

	_ = os.Remove(marker)

	return errNotCached
}

// remember marks an album as having no cover.
//
// Parameters:
//   - name: the cache file name.
func (c *Cache) remember(name string) {
	//nolint:errcheck // A marker that cannot be written only means the source is asked again.
	_ = c.write(name+missExt, func(io.Writer) error { return nil })
}

// sweep lists the kept covers. On the way, it removes the stale markers and the files left
// behind by writes that never finished. Files that are not the cache's own stay.
//
// Parameters:
//   - keep: the name of the file the caller wrote, which is counted but not listed.
//
// Returns:
//   - []cachedFile: the kept covers that may be evicted.
//   - int64: the size of the kept covers together, including the one the caller wrote.
func (c *Cache) sweep(keep string) ([]cachedFile, int64) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, 0
	}

	var (
		covers []cachedFile
		total  int64
	)

	now := time.Now()

	for _, entry := range entries {
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}

		file := cachedFile{modified: info.ModTime(), path: filepath.Join(c.dir, entry.Name()), size: info.Size()}

		switch name := entry.Name(); {
		case strings.HasPrefix(name, tempPrefix):
			removeOlder(file, now, staleTemp)
		case strings.HasSuffix(name, missExt):
			removeOlder(file, now, c.missTTL)
		case strings.HasSuffix(name, pngExt):
			total += file.size

			if name != keep {
				covers = append(covers, file)
			}
		default:
			// The file is not the cache's own.
		}
	}

	return covers, total
}

// keep encodes a cover as a PNG file, stores it, keeps the cache within its budget, and tells the
// callers of [Cache.Stored]. A cover that cannot be stored is returned all the same, and fetched
// again next time.
//
// Parameters:
//   - name: the cache file name.
//   - img: the cover.
//
// Returns:
//   - *kept: the cover with its file, which is nil when the cover did not encode.
func (c *Cache) keep(name string, img image.Image) *kept {
	var file bytes.Buffer

	err := c.encoder.Encode(&file, img)
	if err != nil {
		return &kept{img: img, file: nil}
	}

	err = c.write(name+pngExt, func(w io.Writer) error {
		_, writeErr := w.Write(file.Bytes())

		return writeErr //nolint:wrapcheck // The write below names the failure.
	})
	if err == nil {
		c.trim(name+pngExt, int64(file.Len()))
		c.tell()
	}

	return &kept{img: img, file: file.Bytes()}
}

// trim removes the least recently used covers until the cache fits its budget.
//
// It never removes the file the caller wrote, but removes the stale markers and the files left
// behind by writes that never finished. Once it has swept the cache, it counts what is written and
// sweeps again only when the count passes the budget. The count can only be too high, so a cache
// past its budget is always swept.
//
// Parameters:
//   - keep: the name of the file the caller wrote.
//   - size: the size of that file.
func (c *Cache) trim(keep string, size int64) {
	if c.swept.Load() && c.used.Add(size) <= c.budget {
		return
	}

	covers, total := c.sweep(keep)

	slices.SortFunc(covers, func(a, b cachedFile) int {
		return cmp.Or(a.modified.Compare(b.modified), strings.Compare(a.path, b.path))
	})

	for _, cover := range covers {
		if total <= c.budget {
			break
		}

		if os.Remove(cover.path) == nil {
			total -= cover.size
		}
	}

	c.used.Store(total)
	c.swept.Store(true)
}

// write writes a cache file atomically, into a temporary file that is renamed into place. A reader
// gets the whole file or none of it. The file's change time is set to now, which orders eviction
// and ages markers.
//
// Parameters:
//   - name: the file's name in the cache directory.
//   - fill: writes the file's content.
//
// Returns:
//   - error: the failure to create, fill, or rename the file, which leaves no file behind.
func (c *Cache) write(name string, fill func(w io.Writer) error) error {
	err := os.MkdirAll(c.dir, dirMode)
	if err != nil {
		return fmt.Errorf("create art cache: %w", err)
	}

	temp, err := os.CreateTemp(c.dir, tempPrefix+"*")
	if err != nil {
		return fmt.Errorf("write cover: %w", err)
	}

	tempPath := temp.Name()

	now := time.Now()

	err = errors.Join(fill(temp), temp.Close())
	if err == nil {
		err = os.Chtimes(tempPath, now, now)
	}

	if err == nil {
		err = os.Rename(tempPath, filepath.Join(c.dir, name))
	}

	if err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("write cover: %w", err)
	}

	return nil
}

// removeOlder removes a file last changed longer ago than age.
//
// Parameters:
//   - file: the file.
//   - now: the current time.
//   - age: how old the file may be.
func removeOlder(file cachedFile, now time.Time, age time.Duration) {
	if now.Sub(file.modified) > age {
		_ = os.Remove(file.path)
	}
}

// touch marks a cached file as used now, which makes it the last one eviction removes.
//
// Parameters:
//   - path: the file.
func touch(path string) {
	now := time.Now()

	_ = os.Chtimes(path, now, now) //nolint:errcheck // A file whose time cannot be set is only evicted sooner.
}

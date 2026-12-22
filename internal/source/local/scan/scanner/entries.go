// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// entries reads the index's entries for the tracks of one tree in path order.
//
// It reads 500 at a time. A scan that walks the tree in the same order compares each file with its
// entry as it goes. It has one page of the index in memory at a time, whatever the size of the
// index.
type entries struct {
	// db is the store that contains the index.
	db *store.Store
	// root is the music folder, whose tracks alone are read.
	root string
	// exact is the path of the tree's start, whose entry is read first when the start is a file. It
	// is nil for a whole music folder and once the entry was read.
	exact []byte
	// after is the path the next page starts after.
	after []byte
	// before is the path the tree's entries end before.
	before []byte
	// page holds the entries read last.
	page []entry
	// gone lists the paths of the entries the scan passed without finding their files.
	gone []string
	// next is the place in page of the entry the scan has come to.
	next int
	// done reports whether the index has no entry after the page.
	done bool
}

// entry is the index's entry for one track.
type entry struct {
	// path is the file's full path.
	path string
	// held is what the index records about the file.
	held indexed
}

// entryPage is how many entries one read of the index returns.
const entryPage = 500

// entriesUnder returns the index's entries for the tracks under a start inside a music folder.
//
// Those are the track at the start itself and every track whose path begins with the start and a
// separator. The separator stops a folder named Music2 from being taken for one inside Music. It
// reads nothing until the first entry is requested.
//
// Parameters:
//   - root: the music folder.
//   - start: the folder or file inside root, with forward slashes, or "." for root itself.
//
// Returns:
//   - *entries: the entries.
func (s *Scanner) entriesUnder(root, start string) *entries {
	at := filepath.Join(root, filepath.FromSlash(start))

	after, before := pathsUnder(at)

	held := &entries{
		db: s.db, root: root, exact: nil, after: after, before: before, page: nil, gone: nil, next: 0,
		done: false,
	}

	if start != "." {
		held.exact = []byte(at)
	}

	return held
}

// peek returns the entry the scan has come to, and reads the next page of the index when the scan
// has passed the last one.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - *entry: the entry, or nil when the index has no more.
//   - error: the read failure.
func (e *entries) peek(ctx context.Context) (*entry, error) {
	for e.next == len(e.page) && !e.done {
		err := e.read(ctx)
		if err != nil {
			return nil, err
		}
	}

	if e.next == len(e.page) {
		return nil, nil //nolint:nilnil // No entry and no failure is the end of the index.
	}

	return &e.page[e.next], nil
}

// read reads the next page of the index. It gives the entry of the tree's start, when the start may
// be a file, and then the entries under it.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - error: the read failure.
func (e *entries) read(ctx context.Context) error {
	// The unary plus keeps SQLite from reading every track of root through the index of the roots,
	// so it reads the paths in order from theirs.
	query, args := `
		SELECT path, size, mtime, probed, tags_read FROM tracks
		WHERE +root = ? AND path > ? AND path < ? ORDER BY path LIMIT ?`,
		[]any{e.root, e.after, e.before, entryPage}

	start := e.exact != nil
	if start {
		query, args = "SELECT path, size, mtime, probed, tags_read FROM tracks WHERE +root = ? AND path = ?",
			[]any{e.root, e.exact}
	}

	rows, err := e.db.Read().QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("load index: %w", err)
	}

	defer rows.Close()

	e.page, e.next, e.exact = e.page[:0], 0, nil

	for rows.Next() {
		var (
			// The path is read in place, since the entry stores a copy of it as a string.
			path sql.RawBytes
			held indexed
		)

		err = rows.Scan(&path, &held.version.size, &held.version.mtime, &held.probed, &held.tagsRead)
		if err != nil {
			return fmt.Errorf("load index: %w", err)
		}

		e.page = append(e.page, entry{path: string(path), held: held})
	}

	err = rows.Err()
	if err != nil {
		return fmt.Errorf("load index: %w", err)
	}

	if start {
		return nil
	}

	if len(e.page) < entryPage {
		e.done = true

		return nil
	}

	e.after = []byte(e.page[len(e.page)-1].path)

	return nil
}

// rest lists every entry the scan has not come to yet as gone, such as when the walk has ended and
// the files of those entries were not found.
//
// Parameters:
//   - ctx: bounds the reads.
//
// Returns:
//   - error: the read failure.
func (e *entries) rest(ctx context.Context) error {
	for {
		current, err := e.peek(ctx)
		if err != nil || current == nil {
			return err
		}

		e.gone = append(e.gone, current.path)

		e.next++
	}
}

// take returns the index's entry for the file at a path. It first lists as gone every entry of the
// index that sorts before the path, since a walk in path order did not find their files.
//
// Parameters:
//   - ctx: bounds the reads.
//   - path: the file's full path, after every path taken before it.
//
// Returns:
//   - indexed: what the index records about the file.
//   - bool: whether the file is in the index.
//   - error: the read failure.
func (e *entries) take(ctx context.Context, path string) (indexed, bool, error) {
	for {
		current, err := e.peek(ctx)
		if err != nil || current == nil || current.path > path {
			return indexed{version: stamp{size: 0, mtime: 0}, probed: false, tagsRead: false}, false, err
		}

		e.next++

		if current.path == path {
			return current.held, true, nil
		}

		e.gone = append(e.gone, current.path)
	}
}

// pathsUnder returns the bounds of the paths inside a folder, as the index stores them.
//
// Parameters:
//   - dir: the folder's path, or "" for every path.
//
// Returns:
//   - after: the bytes every path inside the folder sorts after.
//   - before: the bytes every path inside the folder sorts before.
//
//nolint:nonamedreturns // Same-type returns need names.
func pathsUnder(dir string) (after, before []byte) {
	if dir == "" {
		return []byte{0}, []byte{math.MaxUint8}
	}

	// A folder that is a filesystem root ends with the separator already.
	prefix := dir
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}

	// Paths stored as blobs compare byte by byte. The paths under the folder then sort after the
	// folder with a separator, and before the folder with the byte that follows the separator.
	before = []byte(prefix)
	before[len(before)-1]++

	return []byte(prefix), before
}

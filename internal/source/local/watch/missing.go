// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"os"
	"slices"
)

// found reports whether a missing music folder holds files again, as when its share is mounted
// at last. Then it takes the folder as a new one. The type of its file system is read afresh, so
// it is watched when it is local and checked on a timer when it is a network share.
//
// Parameters:
//   - ctx: stops the walk of a folder watched again.
//   - root: the missing music folder.
//
// Returns:
//   - bool: whether the folder holds files again, so it is rescanned.
func (l *loop) found(ctx context.Context, root string) bool {
	if !holdsFiles(root) {
		return false
	}

	delete(l.missing, root)
	delete(l.polled, root)

	l.watchRoot(ctx, root)

	return true
}

// lose takes in a music folder that is missing. It went away while watched, or a scan found it
// missing. A share that is not mounted is such a folder, and a watch would watch its empty mount
// point for good. Its watches are dropped and it is checked on a timer. Each check looks for
// files in it before it rescans it. Its tracks are kept, since the scan finds it missing.
//
// Parameters:
//   - root: the music folder.
func (l *loop) lose(root string) {
	if !l.plan.watch || !slices.Contains(l.plan.roots, root) || l.missing[root] {
		return
	}

	l.fallBack(root, errGone)

	l.missing[root] = true

	l.resetTicker()
	l.report()
}

// holdsFiles reports whether a folder can be read and holds at least one entry.
//
// Parameters:
//   - path: the folder.
//
// Returns:
//   - bool: whether the folder holds anything.
func holdsFiles(path string) bool {
	dir, err := os.Open(path)
	if err != nil {
		return false
	}

	defer dir.Close()

	names, err := dir.Readdirnames(1)

	return err == nil && len(names) > 0
}

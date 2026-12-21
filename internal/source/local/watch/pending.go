// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"maps"
	"slices"
	"time"
)

// batch is what changed in the music folders since the last rescan started, and when its
// rescan is due.
type batch struct {
	// paths holds the changed paths of each music folder, by the folder.
	paths map[string]map[string]bool
	// first is when the first change of the batch came, or the zero time while it is empty.
	first time.Time
	// due is when the batch is rescanned.
	due time.Time
	// full reports whether every music folder is rescanned whole, which includes each changed path.
	full bool
}

// job is one rescan: of every music folder whole, or of the paths that changed.
type job struct {
	// paths holds the paths of each music folder to rescan, in order, or nil for a rescan of
	// every folder.
	paths map[string][]string
	// roots are the music folders a full rescan covers.
	roots []string
	// full reports whether every music folder is rescanned whole.
	full bool
}

// newBatch returns an empty batch.
//
// Returns:
//   - batch: the batch.
func newBatch() batch {
	return batch{paths: map[string]map[string]bool{}, first: time.Time{}, due: time.Time{}, full: false}
}

// add records a changed path. The rescan is due a short wait after the last change and at most a
// longer one after the first, so a long burst of changes is still rescanned as it goes.
//
// Parameters:
//   - root: the music folder.
//   - path: the path that changed, or root itself for the whole folder.
//   - now: the time of the change.
//   - wait: how long the rescan waits for more changes.
//   - most: the longest the batch waits after its first change.
func (b *batch) add(root, path string, now time.Time, wait, most time.Duration) {
	if b.paths[root] == nil {
		b.paths[root] = map[string]bool{}
	}

	b.paths[root][path] = true

	b.settle(now, wait, most)
}

// addFull records that every music folder is rescanned whole.
//
// Parameters:
//   - now: the time of the change.
//   - wait: how long the rescan waits for more changes.
//   - most: the longest the batch waits after its first change.
func (b *batch) addFull(now time.Time, wait, most time.Duration) {
	b.full = true

	b.settle(now, wait, most)
}

// empty reports whether nothing changed since the last rescan started.
//
// Returns:
//   - bool: whether there is nothing to rescan.
func (b *batch) empty() bool {
	return !b.full && len(b.paths) == 0
}

// keep drops the paths of music folders that are not among the roots. It also drops a full rescan
// when there is no music folder left, which leaves the index's tracks in place.
//
// Parameters:
//   - roots: the music folders of the settings.
func (b *batch) keep(roots []string) {
	maps.DeleteFunc(b.paths, func(root string, _ map[string]bool) bool { return !slices.Contains(roots, root) })

	if len(roots) == 0 {
		b.full = false
	}

	if b.empty() {
		b.first = time.Time{}
	}
}

// settle moves when the batch is due after a change.
//
// Parameters:
//   - now: the time of the change.
//   - wait: how long the rescan waits for more changes.
//   - most: the longest the batch waits after its first change.
func (b *batch) settle(now time.Time, wait, most time.Duration) {
	if b.first.IsZero() {
		b.first = now
	}

	b.due = now.Add(wait)

	if last := b.first.Add(most); last.Before(b.due) {
		b.due = last
	}
}

// take returns the rescan of the batch and empties it.
//
// Parameters:
//   - roots: the music folders of the settings, which a full rescan covers.
//
// Returns:
//   - job: the rescan.
func (b *batch) take(roots []string) job {
	next := job{paths: nil, roots: nil, full: b.full}

	if b.full {
		next.roots = slices.Clone(roots)
	} else {
		next.paths = make(map[string][]string, len(b.paths))
		for root, set := range b.paths {
			next.paths[root] = slices.Sorted(maps.Keys(set))
		}
	}

	*b = newBatch()

	return next
}

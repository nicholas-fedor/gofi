// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"errors"
	"os"
	"time"

	"github.com/fsnotify/fsnotify"
)

// treeNotifier is a notifier that watches a folder and every folder under it through one handle.
//
// Windows refuses to rename a folder while a folder under it is open. fsnotify opens each folder it
// watches, which would stop the user from renaming an artist's folder while gofi runs.
type treeNotifier struct {
	// events receives the changes of every tree.
	events chan fsnotify.Event
	// errs receives the failures of every tree.
	errs chan error
	// trees holds the watched trees by their top folder. Only the watcher's goroutine uses it.
	trees map[string]*folderTree
	// check is how often each tree checks that its top folder is still in its place.
	check time.Duration
}

// checkEvery is how often a tree checks that its top folder is still in its place.
const checkEvery = 30 * time.Second

// treeNotifier reports the changes the folders are watched for.
var _ notifier = (*treeNotifier)(nil)

// Add watches a folder and every folder under it. A folder inside a watched one needs no watch of
// its own.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: the failure to open the folder or to watch it, such as on a drive that reports no
//     changes.
func (n *treeNotifier) Add(name string) error {
	if n.covered(name) {
		return nil
	}

	tree, err := openTree(name, n.check)
	if err != nil {
		return err
	}

	// Windows collects changes from the first read on, so the folder is watched once that started.
	started := make(chan error, 1)

	tree.reads.Go(func() { tree.run(started, n.events, n.errs) })

	err = <-started
	if err != nil {
		return &os.PathError{Op: "watch", Path: name, Err: errors.Join(err, tree.end())}
	}

	n.trees[name] = tree

	return nil
}

// Close drops every watch and closes the channels.
//
// Returns:
//   - error: the failures to close the folders, joined.
func (n *treeNotifier) Close() error {
	errs := make([]error, 0, len(n.trees))

	for _, tree := range n.trees {
		errs = append(errs, tree.end())
	}

	clear(n.trees)
	close(n.events)
	close(n.errs)

	return errors.Join(errs...)
}

// Errors returns the failures.
//
// Returns:
//   - <-chan error: the failures.
func (n *treeNotifier) Errors() <-chan error {
	return n.errs
}

// Events returns the changes.
//
// Returns:
//   - <-chan fsnotify.Event: the changes.
func (n *treeNotifier) Events() <-chan fsnotify.Event {
	return n.events
}

// Remove drops the watch of a folder. The watch of a folder inside a watched one stays, since it is
// that of the folder above.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: [fsnotify.ErrNonExistentWatch] for a folder not watched, or the failure to close the
//     folder.
func (n *treeNotifier) Remove(name string) error {
	tree, ok := n.trees[name]
	if !ok {
		if n.covered(name) {
			return nil
		}

		return fsnotify.ErrNonExistentWatch
	}

	delete(n.trees, name)

	return tree.end()
}

// covered reports whether a folder is watched, by itself or as part of a tree.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - bool: whether it is watched.
func (n *treeNotifier) covered(name string) bool {
	for dir := range n.trees {
		if within(name, dir) {
			return true
		}
	}

	return false
}

// openFS opens a notifier that watches each folder with every folder under it.
//
// Returns:
//   - *treeNotifier: the notifier.
//   - error: nil.
func openFS() (*treeNotifier, error) {
	return &treeNotifier{
		events: make(chan fsnotify.Event), errs: make(chan error), trees: map[string]*folderTree{}, check: checkEvery,
	}, nil
}

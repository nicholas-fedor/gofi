// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"fmt"

	"github.com/fsnotify/fsnotify"
)

// notifier reports the changes in watched folders, as [fsnotify.Watcher] does. A folder's watch
// covers the folder's own entries, not those of the folders under it.
type notifier interface {
	// Add watches a folder.
	Add(name string) error
	// Remove drops the watch of a folder.
	Remove(name string) error
	// Close drops every watch and closes the channels.
	Close() error
	// Events returns the changes.
	Events() <-chan fsnotify.Event
	// Errors returns the failures, such as [fsnotify.ErrEventOverflow].
	Errors() <-chan error
}

// fsNotifier is a notifier backed by fsnotify: inotify on Linux, kqueue on macOS and
// ReadDirectoryChangesW on Windows.
type fsNotifier struct {
	// watcher is the fsnotify watcher.
	watcher *fsnotify.Watcher
}

// fsNotifier reports the changes the folders are watched for.
var _ notifier = (*fsNotifier)(nil)

// Add watches a folder.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: the failure, such as the watch limit.
func (n *fsNotifier) Add(name string) error {
	return n.watcher.Add(name) //nolint:wrapcheck // The loop tells the watch limit apart, and wraps the rest.
}

// Close drops every watch and closes the channels.
//
// Returns:
//   - error: the close failure.
func (n *fsNotifier) Close() error {
	err := n.watcher.Close()
	if err != nil {
		return fmt.Errorf("close the watch: %w", err)
	}

	return nil
}

// Errors returns the failures.
//
// Returns:
//   - <-chan error: the failures.
func (n *fsNotifier) Errors() <-chan error {
	return n.watcher.Errors
}

// Events returns the changes.
//
// Returns:
//   - <-chan fsnotify.Event: the changes.
func (n *fsNotifier) Events() <-chan fsnotify.Event {
	return n.watcher.Events
}

// Remove drops the watch of a folder.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: [fsnotify.ErrNonExistentWatch] for a folder not watched, or the failure.
func (n *fsNotifier) Remove(name string) error {
	return n.watcher.Remove(name) //nolint:wrapcheck // The loop tells a watch already gone apart.
}

// openFS opens a notifier backed by fsnotify.
//
// Returns:
//   - *fsNotifier: the notifier.
//   - error: the failure to open it, such as too many inotify instances.
func openFS() (*fsNotifier, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("open a watch: %w", err)
	}

	return &fsNotifier{watcher: watcher}, nil
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import "github.com/fsnotify/fsnotify"

// notifier reports the changes in watched folders. The watcher adds every folder under a music
// folder, since the watch of a folder need not cover those under it.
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

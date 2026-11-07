// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package queue holds the queue as plain data. An [Item] is a track as the queue holds it, and
// an [Entry] is an item with its ID. A [Queue] keeps the entries and their play order, with the
// repeat and shuffle modes. Only the playback controller's goroutine holds a Queue, so it takes
// no lock. The package also builds the items of tracks and lists, matches items to what a view
// shows, keeps the [Saved] state that outlives the process, and names the entries that failed to
// play.
package queue

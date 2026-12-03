// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// ContextMenu is a view's part of the context menu of the row a right click hit: the title the
// menu shows and the entries that are the view's own. The TUI adds the entries the shared keys
// act with on the row [Shown.Focused] returns.
type ContextMenu struct {
	// Title names the row, such as a track's title.
	Title string
	// Entries are the view's own entries, such as Play, each naming the key that does the same.
	Entries []menu.ContextItem
}

// PlayEntries returns the entries a track's context menu takes from a list where enter plays the
// track and a adds it: Play and Add to queue.
//
// Returns:
//   - []menu.ContextItem: the entries.
func PlayEntries() []menu.ContextItem {
	return []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
	}
}

// QueueEntries returns the entries a queue entry's context menu takes from the queue's keys: Play,
// Move up unless the entry is first, Move down unless it is last, and Remove.
//
// Parameters:
//   - at: the entry's position in play order.
//   - count: how many entries the queue holds.
//
// Returns:
//   - []menu.ContextItem: the entries.
func QueueEntries(at, count int) []menu.ContextItem {
	entries := []menu.ContextItem{{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter}}

	if at > 0 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveUpLabel, Key: keymap.MoveUp})
	}

	if at < count-1 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveDownLabel, Key: keymap.MoveDown})
	}

	return append(entries, menu.ContextItem{Ask: nil, Label: caption.RemoveLabel, Key: keymap.Remove})
}

// TrackEntries returns the entries a track's context menu takes from a list of tracks where A also
// adds the track's album: the [PlayEntries], then Add album.
//
// Returns:
//   - []menu.ContextItem: the entries.
func TrackEntries() []menu.ContextItem {
	return append(PlayEntries(), menu.ContextItem{Ask: nil, Label: caption.AddAlbumLabel, Key: keymap.AddAlbum})
}

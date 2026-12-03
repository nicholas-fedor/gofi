// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// addAlbum appends every track of the playlist that can play to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded or none can play.
func (d *Detail) addAlbum() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	items, ctrl := d.queue(), d.ctrl
	if len(items) == 0 {
		return nil
	}

	return d.call(func(ctx context.Context) error { return view.AddToQueue(ctx, ctrl, items) })
}

// EnqueueTrack hands the tracks the user picked, or the track under the cursor, to the queue, as a
// and Play next do. It leaves out an entry of one of gofi's own playlists that can no longer play,
// and a track its source found cannot play.
//
// Parameters:
//   - act: how the tracks join the queue.
//
// Returns:
//   - tea.Cmd: the player's call, or nil while no track has loaded.
func (d *Detail) EnqueueTrack(act view.Enqueue) tea.Cmd {
	places := d.list.PickedPlaces()
	if len(places) == 0 && d.list.Pos.Cursor < len(d.list.Tracks) {
		places = []int{d.list.Pos.Cursor}
	}

	items := d.itemsAt(places)
	if len(items) == 0 {
		return nil
	}

	ctrl := d.ctrl

	return d.call(func(ctx context.Context) error { return act(ctx, ctrl, items) })
}

// itemsAt returns the queue items of the rows at places in the list, leaving out an entry of one
// of gofi's own playlists that can no longer play and a track its source found cannot play.
//
// Parameters:
//   - places: the places, in the order the items queue.
//
// Returns:
//   - []queue.Item: the items, or nil when none can play.
func (d *Detail) itemsAt(places []int) []queue.Item {
	list := d.openList()

	var items []queue.Item

	for _, at := range places {
		if library.IsGone(d.gone, &d.list.Tracks[at]) {
			continue
		}

		if item, ok := list.Item(at); ok {
			items = append(items, item)
		}
	}

	return items
}

// play replaces the queue with the playlist and plays it from the track under the cursor. With
// rows picked, it queues those that can play alone and plays the first.
//
// A gofi playlist's detail queues the entries that can still play, from the one under the cursor
// or the first after it that can. Another playlist's detail leaves out the tracks its source
// found cannot play the same way, so playing it runs nothing for them. Enter on a SoundCloud
// track that does not play in full plays nothing.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded, or when no entry from the
//     cursor on can play.
func (d *Detail) play() tea.Cmd {
	if len(d.list.Tracks) == 0 || d.heldBack() {
		return nil
	}

	items, start := d.openList().Queue(d.list.Pos.Cursor)
	if places := d.list.PickedPlaces(); len(places) > 0 {
		items, start = d.itemsAt(places), 0
	}

	if start >= len(items) {
		return nil
	}

	ctrl := d.ctrl

	return d.call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// queue returns the queue items that play the detail's tracks.
//
// For a playlist, they are the tracks its source does not know to be unavailable, as
// [queue.OfList] makes them. For one of gofi's own playlists, they are the entries that can still
// play, as they are. For Favorites or Recently played, they are the tracks that can play.
//
// Returns:
//   - []queue.Item: the items, in order.
func (d *Detail) queue() []queue.Item {
	items, _ := d.openList().Queue(0)

	return items
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// tracksMsg delivers the tracks of the album the detail asked for, or why they could not
// be loaded.
type tracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the album's source, for the source's status.
	key string
	// ref is the Ref of the album.
	ref string
	// tracks are the album's tracks.
	tracks []catalog.Track
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// Load asks the active source for the tracks of the open album under the current
// generation, unless they were asked for in it already.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks. It is nil while the detail is closed, while
//     there is no active source, and once the tracks were asked for in this generation.
func (d *Detail) Load() tea.Cmd {
	src, ok := d.rt.Lineup.Active()
	if !d.shown || !ok {
		return nil
	}

	ctx, gen := d.rt.Lineup.Generation()
	if d.list.Gen == gen {
		return nil
	}

	key, ref, browser := d.album.Source, d.album.Ref, src.Browser

	d.list.Start(gen)

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return tracksMsg{err: fmt.Errorf("load album: %w", err), key: key, ref: ref, tracks: nil, gen: gen}
		}

		return tracksMsg{err: nil, key: key, ref: ref, tracks: tracks, gen: gen}
	}
}

// Update takes in the tracks of the open album and reports how they loaded to the lineup. The
// cursor goes to the track the detail opened on, where the album holds it. An answer for another
// album, from an older generation, or for a detail that has closed is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was the detail's.
func (d *Detail) Update(msg tea.Msg) bool {
	loaded, ok := msg.(tracksMsg)
	if !ok {
		return false
	}

	if !d.shown || loaded.gen != d.list.Gen || loaded.key != d.album.Source || loaded.ref != d.album.Ref {
		return true
	}

	d.list.Land(loaded.tracks, loaded.err)
	d.rt.Lineup.Report(loaded.gen, loaded.key, loaded.err)

	focus := d.focus

	d.focus = ""

	at := slices.IndexFunc(d.list.Tracks, func(track catalog.Track) bool { return focus != "" && track.Ref == focus })
	if at >= 0 {
		d.list.Point(at)
	}

	return true
}

// EnqueueTrack hands the tracks the user picked, or the track under the cursor, to the queue, as a
// and Play next do.
//
// Parameters:
//   - act: how the tracks join the queue.
//
// Returns:
//   - tea.Cmd: the player's call, or nil while no track has loaded.
func (d *Detail) EnqueueTrack(act view.Enqueue) tea.Cmd {
	if picked := d.pickedItems(); len(picked) > 0 {
		return d.enqueue(picked, act)
	}

	if len(d.list.Tracks) == 0 {
		return nil
	}

	at := d.list.Pos.Cursor

	return d.enqueue(queue.Of(d.list.Tracks)[at:at+1], act)
}

// addAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (d *Detail) addAlbum() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	return d.enqueue(queue.Of(d.list.Tracks), view.AddToQueue)
}

// enqueue hands items to the queue.
//
// Parameters:
//   - items: the items.
//   - act: how they join the queue.
//
// Returns:
//   - tea.Cmd: the player's call.
func (d *Detail) enqueue(items []queue.Item, act view.Enqueue) tea.Cmd {
	player := d.rt.Player

	return d.rt.Call(func(ctx context.Context) error { return act(ctx, player, items) })
}

// play replaces the queue with the album and plays it from the track under the cursor. With
// tracks picked, it queues them alone and plays the first.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded.
func (d *Detail) play() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	items, start, player := queue.Of(d.list.Tracks), d.list.Pos.Cursor, d.rt.Player
	if picked := d.pickedItems(); len(picked) > 0 {
		items, start = picked, 0
	}

	return d.rt.Call(func(ctx context.Context) error {
		err := player.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// pickedItems returns the queue items of the tracks the user picked, each with its place on the
// full album.
//
// Returns:
//   - []queue.Item: the items, in album order, or nil while none is picked.
func (d *Detail) pickedItems() []queue.Item {
	places := d.list.PickedPlaces()
	if len(places) == 0 {
		return nil
	}

	album := queue.Of(d.list.Tracks)
	items := make([]queue.Item, 0, len(places))

	for _, at := range places {
		items = append(items, album[at])
	}

	return items
}

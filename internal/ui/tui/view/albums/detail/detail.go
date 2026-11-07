// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Detail is the album detail the Albums view shows in place of its list while it is open: one
// album's cover, title, artist and meta row above its tracks, which load from the active source
// under the lineup's generation.
//
// It holds no lock, so only the update loop may use it.
type Detail struct {
	// rt is what the detail reaches outside itself through.
	rt *view.Runtime
	// album is the album.
	album media.Album
	// list holds the album's tracks, the cursor and the scroll position.
	list detail.List
	// height is the main panel's height, border included.
	height int
	// shown reports whether the detail is open.
	shown bool
}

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
	tracks []media.Track
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// New returns the album detail closed.
//
// Parameters:
//   - rt: the player that plays the album, the lineup whose active source lists its tracks, and
//     how its calls run.
//
// Returns:
//   - *Detail: the detail.
func New(rt *view.Runtime) *Detail {
	return &Detail{
		rt: rt, album: media.Album{}, height: 0, shown: false,
		list: detail.List{
			Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
		},
	}
}

// Album returns the album the detail shows.
//
// Returns:
//   - media.Album: the album.
//   - bool: whether the detail shows.
func (d *Detail) Album() (media.Album, bool) {
	if !d.shown {
		return media.Album{}, false
	}

	return d.album, true
}

// Art returns the art tile the detail shows: its album's cover.
//
// Returns:
//   - []artwork.Want: the tile.
func (d *Detail) Art() []artwork.Want {
	return []artwork.Want{detail.Art(&d.album)}
}

// Close closes the album detail, which shows the Albums view's list or grid again.
func (d *Detail) Close() {
	d.shown = false
}

// Focused returns the row the shared keys act on: the track under the cursor.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded track.
func (d *Detail) Focused() (view.Row, bool) {
	row := view.RowOf(favorites.KindTrack)

	if d.list.Pos.Cursor >= len(d.list.Tracks) {
		return row, false
	}

	row.Track = d.list.Tracks[d.list.Pos.Cursor]

	return row, true
}

// Load asks the active source for the tracks of the open album under the current
// generation, unless they were asked for in it already.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when no detail shows, no source is
//     active, or the tracks were asked for in this generation.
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

// Marked appends the keys of the album the detail shows and of its tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the detail's.
func (d *Detail) Marked(keys []favorites.Key) []favorites.Key {
	keys = append(keys, favorites.AlbumKey(&d.album))

	return view.TrackKeys(keys, slices.Values(d.list.Tracks))
}

// Open shows the album detail of an album of the active source in place of the Albums view's
// list, and asks the source for its tracks.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when there is no active source.
func (d *Detail) Open(album *media.Album) tea.Cmd {
	d.album, d.shown = *album, true
	d.list = detail.List{
		Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
	}

	d.list.Resize(d.height)

	return d.Load()
}

// Resize fits the detail's tracks to the main panel's height, border included.
//
// Parameters:
//   - height: the panel's height.
func (d *Detail) Resize(height int) {
	d.height = height

	if d.shown {
		d.list.Resize(height)
	}
}

// Showing reports whether the detail is open.
//
// Returns:
//   - bool: whether it is.
func (d *Detail) Showing() bool {
	return d.shown
}

// Tracks returns the tracks of the album the detail shows that have loaded.
//
// Returns:
//   - []media.Track: the tracks, in order, or nil while no detail shows.
func (d *Detail) Tracks() []media.Track {
	if !d.shown {
		return nil
	}

	return d.list.Tracks
}

// Update takes in the tracks of the open album and reports how they loaded to the lineup. An
// answer for another album, from an older generation, or for a detail that has closed is dropped.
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

	return true
}

// add appends items to the queue.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - tea.Cmd: the add command.
func (d *Detail) add(items []playback.Item) tea.Cmd {
	player := d.rt.Player

	return d.rt.Call(func(ctx context.Context) error {
		err := player.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// addAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (d *Detail) addAlbum() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	return d.add(playback.QueueOf(d.list.Tracks))
}

// addTrack appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (d *Detail) addTrack() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	at := d.list.Pos.Cursor

	return d.add(playback.QueueOf(d.list.Tracks)[at : at+1])
}

// play replaces the queue with the album and plays it from the track under the cursor.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded.
func (d *Detail) play() tea.Cmd {
	if len(d.list.Tracks) == 0 {
		return nil
	}

	items, start, player := playback.QueueOf(d.list.Tracks), d.list.Pos.Cursor, d.rt.Player

	return d.rt.Call(func(ctx context.Context) error {
		err := player.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

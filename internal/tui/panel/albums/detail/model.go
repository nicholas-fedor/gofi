// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Detail is the album detail, which the Albums view shows in place of its list while it is open. It
// has one album's cover, title, artist, and meta row above its tracks, which load from the active
// source under the lineup's generation.
//
// It holds no lock, so only the update loop may use it.
type Detail struct {
	// rt is what the detail reaches outside itself through.
	rt *view.Runtime
	// focus is the Ref of the track the cursor goes to once the tracks load, or "".
	focus string
	// album is what the Albums view's row opened.
	album catalog.Album
	// list holds the album's tracks, the cursor, and the scroll position.
	list detail.List
	// height is the main panel's height, border included.
	height int
	// shown reports whether the detail is open.
	shown bool
}

// New returns the album detail closed.
//
// Parameters:
//   - rt: the player that plays the album, the lineup whose active source lists its tracks, and
//     how its calls run.
//
// Returns:
//   - *Detail: the widget.
func New(rt *view.Runtime) *Detail {
	return &Detail{
		rt: rt, album: catalog.Album{}, focus: "", height: 0, shown: false,
		list: detail.List{
			Err: nil, Selection: paging.Selection[int]{}, Tracks: nil,
			Pos: paging.Position{Cursor: 0, Offset: 0, Free: false}, Rows: 0, Gen: 0, Loaded: false,
		},
	}
}

// Album returns the album the detail shows.
//
// Returns:
//   - catalog.Album: the album.
//   - bool: whether the detail shows.
func (d *Detail) Album() (catalog.Album, bool) {
	if !d.shown {
		return catalog.Album{}, false
	}

	return d.album, true
}

// Art returns the art tile the detail shows, its album's cover.
//
// Returns:
//   - []artwork.Want: the tile.
func (d *Detail) Art() []artwork.Want {
	return []artwork.Want{detail.Art(d.album.Source, d.album.Ref)}
}

// Close closes the album detail, which shows the Albums view's list or grid again.
func (d *Detail) Close() {
	d.shown = false
}

// Focused returns the row the shared keys act on, the track under the cursor.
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

// Open shows the album detail of an album of the active source in place of the Albums view's list,
// and asks the source for its tracks.
//
// Parameters:
//   - album: the album.
//   - track: the Ref of the track the cursor goes to once the tracks load, or "" for the first.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when there is no active source.
func (d *Detail) Open(album *catalog.Album, track string) tea.Cmd {
	d.album, d.focus, d.shown = *album, track, true
	d.list = detail.List{
		Err: nil, Selection: paging.Selection[int]{}, Tracks: nil,
		Pos: paging.Position{Cursor: 0, Offset: 0, Free: false}, Rows: 0, Gen: 0, Loaded: false,
	}

	d.list.Resize(d.height)

	return d.Load()
}

// Picked returns the tracks the user picked, in album order.
//
// Returns:
//   - []view.Row: the rows of the tracks, or nil while none is picked.
func (d *Detail) Picked() []view.Row {
	return view.TrackRows(d.list.Picked())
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

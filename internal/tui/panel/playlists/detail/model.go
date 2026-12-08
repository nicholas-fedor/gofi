// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// tracksLoader lists the tracks of a playlist in playlist order, as
// [source.PlaylistBrowser.PlaylistTracks] does.
type tracksLoader func(ctx context.Context, playlist string) ([]catalog.Track, error)

// Library is gofi's own playlists, as the playlist detail and the Playlists view read and change
// them.
type Library interface {
	// Entries returns one page of a playlist's entries, each with whether it can still play.
	Entries(ctx context.Context, id int64, query catalog.ListQuery) (catalog.Page[playlists.Entry], error)
	// Items returns the queue items that play the entries of a playlist that can still play.
	Items(ctx context.Context, id int64) ([]queue.Item, int, error)
	// Remove removes the entries at positions from a playlist.
	Remove(ctx context.Context, name string, positions []int) (playlists.Playlist, error)
	// Move moves an entry of a playlist from one position to another.
	Move(ctx context.Context, name string, from, to int) (playlists.Playlist, error)
	// Delete deletes a playlist, by its ID and the count of entries its question showed.
	Delete(ctx context.Context, id int64, count int) (playlists.Playlist, error)
}

// Builtins lists the rows of gofi's built-in lists, as [library.Lists] does, which the details of
// Favorites and Recently played show.
type Builtins interface {
	// Favorites returns every favorite, newest first, each with whether it can still play.
	Favorites(ctx context.Context) ([]favorites.Favorite, error)
	// Recent returns every play, newest first, each with whether it can still play.
	Recent(ctx context.Context) (library.Plays, error)
}

// StationFinder finds a station the user added, by its ID as a favorite or a play names it.
type StationFinder interface {
	// Find returns the station with an ID.
	Find(ctx context.Context, ref string) (stations.Station, error)
}

// Deps is what the playlist detail edits, plays and names beside the runtime.
type Deps struct {
	// Library is gofi's own playlists, whose keys edit them, or nil while gofi keeps none.
	Library Library
	// Editor changes the playlists of the source the detail's playlist comes from, or is nil for a
	// source whose playlists gofi cannot change.
	Editor source.PlaylistEditor
	// Stations finds the stations of Favorites and Recently played, which enter plays, or is nil
	// while gofi keeps no stations here.
	Stations StationFinder
	// SourceName names a source as the sidebar lists it, for the rows of gofi's own lists.
	SourceName func(key string) string
	// Kinds declares which kinds of source play videos, whose playlists show as videos. It is nil
	// to declare none.
	Kinds accounts.Declarer
	// AskDelete asks before one of gofi's own playlists is deleted.
	AskDelete func(playlist catalog.Playlist) tea.Cmd
	// Edit runs a change to gofi's own playlists outside the update loop and delivers an
	// [EditedMsg].
	Edit func(change func(ctx context.Context) error) tea.Cmd
}

// Rows is where the rows of a playlist detail load from, as the source the detail opened on
// keeps them.
type Rows struct {
	// Builtins lists Favorites and Recently played, or is nil unless the source is gofi's own
	// lists.
	Builtins Builtins
	// Own is gofi's own playlists, whose entries a detail of one of them lists, or nil unless the
	// source is gofi's own lists.
	Own Library
	// Lists returns the tracks of any other playlist of the source.
	Lists source.PlaylistBrowser
}

// Detail is the playlist detail, which the Playlists view shows in place of its listing.
//
// It has one playlist, which shows as an album does, with its tracks or videos once they load
// and the cursor on them. Or it has one of gofi's own lists and its entries. The tracks load
// under the Playlists view's generation. That generation lets the detail drop an answer for a
// playlist that has closed, or one asked for before a refresh.
//
// It holds no lock, so only the update loop may use it.
type Detail struct {
	// lib is gofi's own playlists, whose keys edit them, or nil while gofi keeps none.
	lib Library
	// editor changes the playlist on its source, or is nil for a source whose playlists gofi
	// cannot change.
	editor source.PlaylistEditor
	// stations finds the stations that enter plays, or is nil.
	stations StationFinder
	// ctrl plays the playlist and adds to the queue.
	ctrl view.Player
	// call runs the controller calls outside the update loop.
	call func(fn func(ctx context.Context) error) tea.Cmd
	// now reads the clock, which the Recently played detail's Played column counts from.
	now func() time.Time
	// gone reports which of a playlist's tracks their source found cannot play, or is nil.
	gone func(key, ref string) catalog.Availability
	// sourceName names a source as the sidebar lists it.
	sourceName func(key string) string
	// kinds declares which kinds of source play videos. It is nil to declare none.
	kinds accounts.Declarer
	// askDelete asks before the playlist is deleted.
	askDelete func(playlist catalog.Playlist) tea.Cmd
	// edit runs a change to gofi's own playlists outside the update loop.
	edit func(change func(ctx context.Context) error) tea.Cmd
	// plays are the plays the Recently played detail lists, one per track, with whether each can
	// still play, or none for any other detail.
	plays library.Plays
	// entries are the entries of one of gofi's own playlists, one per track, each with whether it
	// can still play, or nil for any other playlist.
	entries []playlists.Entry
	// origins are the source names of the entries of one of gofi's own playlists, or of the rows of
	// Favorites or Recently played. For a row that cannot play, its origin says why instead. origins
	// are nil for any other playlist.
	origins []string
	// favorites are the favorites of the Favorites detail, one per track, or nil for any other
	// detail.
	favorites []favorites.Favorite
	// playlist is the playlist the detail shows, as the listing gives its row.
	playlist catalog.Playlist
	// list holds the playlist's tracks in playlist order, once they have loaded, and the cursor
	// on them.
	list detail.List
}

// New returns the detail of a playlist, with no tracks loaded and the cursor on the first track.
//
// Parameters:
//   - playlist: the playlist's row.
//   - rt: the player that plays the playlist, how its calls run, the clock and which tracks
//     cannot play.
//   - deps: gofi's own playlists and stations, the sources' names, and how an edit asks and runs.
//
// Returns:
//   - *Detail: the detail.
func New(playlist *catalog.Playlist, rt *view.Runtime, deps *Deps) *Detail {
	return &Detail{
		list: detail.List{
			Err: nil, Selection: paging.Selection[int]{}, Tracks: nil,
			Pos: paging.Position{Cursor: 0, Offset: 0, Free: false}, Rows: 0, Gen: 0, Loaded: false,
		},
		lib:        deps.Library,
		editor:     deps.Editor,
		stations:   deps.Stations,
		ctrl:       rt.Player,
		call:       rt.Call,
		now:        rt.Now,
		gone:       rt.Gone,
		sourceName: deps.SourceName,
		kinds:      deps.Kinds,
		askDelete:  deps.AskDelete,
		edit:       deps.Edit,
		playlist:   *playlist,
		entries:    nil,
		origins:    nil,
		favorites:  nil,
		plays:      library.Plays{Plays: nil, Found: nil},
	}
}

// Art returns the art tile the detail shows, which is its playlist's cover.
//
// Returns:
//   - []artwork.Want: the tile.
func (d *Detail) Art() []artwork.Want {
	return []artwork.Want{detail.Art(d.playlist.Source, d.playlist.Ref)}
}

// Loaded reports whether the detail's tracks have arrived.
//
// Returns:
//   - bool: whether they have.
func (d *Detail) Loaded() bool {
	return d.list.Loaded
}

// Playlist returns the playlist the detail shows, as the listing gives its row.
//
// Returns:
//   - catalog.Playlist: the playlist.
func (d *Detail) Playlist() catalog.Playlist {
	return d.playlist
}

// Resize fits the detail's tracks to the main panel's height, border included.
//
// Parameters:
//   - height: the panel's height.
func (d *Detail) Resize(height int) {
	d.list.Resize(height)
}

// SetPlaylist gives the detail the playlist's row as a new listing gives it.
//
// The detail's title then follows a change such as a gofi playlist renamed by a command.
//
// Parameters:
//   - playlist: the playlist's row.
func (d *Detail) SetPlaylist(playlist *catalog.Playlist) {
	d.playlist = *playlist
}

// Tracks returns the tracks of the detail that have loaded.
//
// Returns:
//   - []catalog.Track: the tracks, in playlist order.
func (d *Detail) Tracks() []catalog.Track {
	return d.list.Tracks
}

// start readies the detail for tracks asked for in a generation.
//
// It drops the tracks, entries, favorites and plays loaded so far. The detail shows its loading
// row until the answer arrives. It puts the cursor on the first track.
//
// Parameters:
//   - gen: the generation, which an answer must match to be kept.
func (d *Detail) start(gen uint64) {
	d.list.Start(gen)

	d.entries, d.favorites, d.plays = nil, nil, library.Plays{Plays: nil, Found: nil}
}

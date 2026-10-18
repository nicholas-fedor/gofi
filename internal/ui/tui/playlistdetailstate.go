// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// playlistTracksLoader lists the tracks of a playlist in playlist order, as
// [sources.PlaylistBrowser.PlaylistTracks] does.
type playlistTracksLoader func(ctx context.Context, playlist string) ([]sources.Track, error)

// playlistDetail is the state of the playlist detail: one playlist, shown as an album, its tracks
// or videos once they load, and the cursor on them, or one of gofi's own lists and its entries.
// The tracks load under the Playlists view's generation, so an answer for a playlist that is no
// longer open, or one asked for before a refresh, is dropped.
type playlistDetail struct {
	// ctrl plays the playlist and adds to the queue.
	ctrl Controls
	// call runs the controller calls outside the update loop.
	call callFunc
	// now reads the clock, which the Recently played detail's Played column counts from.
	now func() time.Time
	// gone reports which of a playlist's tracks their source found cannot play, or is nil.
	gone goneFunc
	// plays are the plays the Recently played detail lists, one per track, with whether each can
	// still play, or none for any other detail.
	plays heardPlays
	// entries are the entries of one of gofi's own playlists, one per track, each with whether it
	// can still play, or nil for any other playlist.
	entries []playlists.Entry
	// origins name the source of each entry of one of gofi's own playlists, or of each row of
	// Favorites or Recently played, or why it cannot play, as entryOrigins gives them, or are nil
	// for any other playlist.
	origins []string
	// favorites are the favorites the Favorites detail lists, one per track, or nil for any other
	// detail.
	favorites []favorites.Favorite
	// album is the playlist's row, which shows it as an album.
	album sources.Album
	// list holds the playlist's tracks in playlist order, once they have loaded, and the cursor
	// on them.
	list albumdetail.List
}

// playlistTracksMsg delivers the tracks of the playlist the playlist detail asked for, or why they
// could not be loaded.
type playlistTracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the playlist's source, for the source's status.
	key string
	// ref is the Ref of the playlist.
	ref string
	// tracks are the playlist's tracks.
	tracks []sources.Track
	// entries are the entries of one of gofi's own playlists, one per track, or nil.
	entries []playlists.Entry
	// favorites are the favorites of the Favorites detail, one per track, or nil.
	favorites []favorites.Favorite
	// plays are the plays of the Recently played detail, one per track, or none.
	plays heardPlays
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// newPlaylistDetail returns the detail of a playlist, with no tracks loaded and the cursor on the
// first track.
//
// Parameters:
//   - playlist: the playlist's row.
//   - ctrl: the controller that plays the playlist and adds to the queue.
//   - call: runs the controller calls outside the update loop, such as [Model.call].
//
// Returns:
//   - *playlistDetail: the detail's state.
func newPlaylistDetail(playlist *sources.Album, ctrl Controls, call callFunc) *playlistDetail {
	return &playlistDetail{
		list: albumdetail.List{
			Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
		},
		ctrl:      ctrl,
		call:      call,
		album:     *playlist,
		entries:   nil,
		origins:   nil,
		favorites: nil,
		plays:     heardPlays{plays: nil, found: nil},
		now:       time.Now,
		gone:      nil,
	}
}

// addAlbum appends every track of the playlist that can play to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded or none can play.
func (s *playlistDetail) addAlbum() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	items, ctrl := s.queue(), s.ctrl
	if len(items) == 0 {
		return nil
	}

	return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// addTrack appends the track under the cursor to the queue, unless it is an entry of one of
// gofi's own playlists that can no longer play, or a track its source found cannot play.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *playlistDetail) addTrack() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	items, ctrl := s.trackQueue()[s.list.Pos.Cursor:s.list.Pos.Cursor+1], s.ctrl
	if s.list.Pos.Cursor < len(s.entries) && s.entries[s.list.Pos.Cursor].Availability != playlists.Available {
		return nil
	}

	if isGone(s.gone, &s.list.Tracks[s.list.Pos.Cursor]) {
		return nil
	}

	if s.builtin() != "" {
		item, ok := s.builtinItem(s.list.Pos.Cursor)
		if !ok {
			return nil
		}

		items = []playback.Item{item}
	}

	return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// key handles a key press of the playlist detail: enter plays the playlist from the track under
// the cursor, a adds that track to the queue, A adds the whole playlist, esc goes back to the
// list of playlists, and the list keys move the cursor. Every other key is the parent's, such as
// the playback keys and the tab keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the play command or an [albumdetail.BackMsg],
//     or nil.
//   - bool: whether the key was the detail's to handle.
func (s *playlistDetail) key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.addTrack(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	case keymap.Esc:
		return albumdetail.Back, true
	default:
		return nil, s.list.Move(key)
	}
}

// land stores the tracks of the open playlist. An answer for another playlist, or from an older
// generation, is dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
//
// Returns:
//   - bool: whether the answer belonged to the open playlist and its generation, so the parent
//     reports it as the source's status.
func (s *playlistDetail) land(msg *playlistTracksMsg) bool {
	if msg.gen != s.list.Gen || msg.key != s.album.Source || msg.ref != s.album.Ref {
		return false
	}

	s.list.Land(msg.tracks, msg.err)

	s.entries = slices.Clone(msg.entries)
	s.favorites = slices.Clone(msg.favorites)
	s.plays = heardPlays{plays: slices.Clone(msg.plays.plays), found: slices.Clone(msg.plays.found)}

	return true
}

// load asks for the playlist's tracks in a generation. It drops the tracks loaded so far, so the
// detail shows its loading row until the answer lands.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer must carry to land.
//   - loader: lists the tracks of a playlist of the playlist's source.
//
// Returns:
//   - tea.Cmd: the command, which delivers a playlistTracksMsg.
func (s *playlistDetail) load(ctx context.Context, gen uint64, loader playlistTracksLoader) tea.Cmd {
	s.start(gen)

	return loadPlaylistTracks(ctx, gen, loader, &s.album)
}

// play replaces the queue with the playlist and plays it from the track under the cursor. A gofi
// playlist's detail queues the entries that can still play, from the one under the cursor or the
// first after it that can, and another playlist's detail leaves out the tracks its source found
// cannot play the same way, so playing it runs nothing for them. Enter on a SoundCloud track that
// does not play in full plays nothing.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded, or when no entry from the
//     cursor on can play.
func (s *playlistDetail) play() tea.Cmd {
	if len(s.list.Tracks) == 0 || s.heldBack() {
		return nil
	}

	var (
		items []playback.Item
		start int
	)

	switch {
	case s.entries != nil:
		items, start = ownQueue(s.entries, s.list.Pos.Cursor)
	case s.builtin() != "":
		items, start = s.builtinStart(s.list.Pos.Cursor)
	default:
		items, start = availableQueue(s.trackQueue(), s.list.Tracks, s.list.Pos.Cursor, s.gone)
	}

	if start >= len(items) {
		return nil
	}

	ctrl := s.ctrl

	return s.call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// queue returns the queue items that play the detail's tracks: a playlist's that its source does
// not know to be unavailable, as playlistQueue makes them, the entries of one of gofi's own
// playlists that can still play, as they are, or the tracks of Favorites or Recently played that
// can.
//
// Returns:
//   - []playback.Item: the items, in order.
func (s *playlistDetail) queue() []playback.Item {
	if s.builtin() != "" {
		items, _ := s.builtinStart(0)

		return items
	}

	if s.entries != nil {
		items, _ := ownQueue(s.entries, 0)

		return items
	}

	items, _ := availableQueue(s.trackQueue(), s.list.Tracks, 0, s.gone)

	return items
}

// start readies the detail for tracks asked for in a generation: it drops the tracks, entries,
// favorites and plays loaded so far, so the detail shows its loading row until the answer lands,
// and puts the cursor on the first track.
//
// Parameters:
//   - gen: the generation, which the answer must carry to land.
func (s *playlistDetail) start(gen uint64) {
	s.list.Start(gen)

	s.entries, s.favorites, s.plays = nil, nil, heardPlays{plays: nil, found: nil}
}

// trackQueue returns one queue item per track of the detail, in order: a playlist's, as
// playlistQueue makes them, or an entry's of one of gofi's own playlists, as it is, whether it can
// play or not.
//
// Returns:
//   - []playback.Item: one item per track.
func (s *playlistDetail) trackQueue() []playback.Item {
	if s.entries == nil {
		return playlistQueue(s.list.Tracks, playlistOrigin(&s.album))
	}

	items := make([]playback.Item, 0, len(s.entries))
	for i := range s.entries {
		items = append(items, s.entries[i].Item)
	}

	return items
}

// loadPlaylistTracks returns the command that loads the tracks of a playlist. The command holds
// copies of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - loader: lists the tracks of a playlist of the playlist's source.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a playlistTracksMsg.
func loadPlaylistTracks(
	ctx context.Context, gen uint64, loader playlistTracksLoader, playlist *sources.Album,
) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := playlistTracksMsg{
			err: nil, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
			plays: heardPlays{plays: nil, found: nil}, gen: gen,
		}

		tracks, err := loader(ctx, ref)
		if err != nil {
			msg.err = fmt.Errorf("load album: %w", err)

			return msg
		}

		msg.tracks = tracks

		return msg
	}
}

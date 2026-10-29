// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// tracksLoader lists the tracks of a playlist in playlist order, as
// [source.PlaylistBrowser.PlaylistTracks] does.
type tracksLoader func(ctx context.Context, playlist string) ([]media.Track, error)

// openPlaylist is the state of the playlist detail. It holds one playlist, shown as an album,
// with its tracks or videos once they load and the cursor on them. Or it holds one of gofi's own
// lists and its entries. The tracks load under the Playlists view's generation. So an answer for
// a playlist that is no longer open, or one asked for before a refresh, is dropped.
type openPlaylist struct {
	// ctrl plays the playlist and adds to the queue.
	ctrl Controls
	// call runs the controller calls outside the update loop.
	call func(fn func(ctx context.Context) error) tea.Cmd
	// now reads the clock, which the Recently played detail's Played column counts from.
	now func() time.Time
	// gone reports which of a playlist's tracks their source found cannot play, or is nil.
	gone func(key, ref string) media.Availability
	// plays are the plays the Recently played detail lists, one per track, with whether each can
	// still play, or none for any other detail.
	plays library.Plays
	// entries are the entries of one of gofi's own playlists, one per track, each with whether it
	// can still play, or nil for any other playlist.
	entries []playlists.Entry
	// origins name the source of each entry of one of gofi's own playlists or each row of Favorites
	// or Recently played. For a row that cannot play, its origin says why instead. origins are nil
	// for any other playlist.
	origins []string
	// favorites are the favorites the Favorites detail lists, one per track, or nil for any other
	// detail.
	favorites []favorites.Favorite
	// album is the playlist's row, which shows it as an album.
	album media.Album
	// list holds the playlist's tracks in playlist order, once they have loaded, and the cursor
	// on them.
	list detail.List
}

// newDetail returns the detail of a playlist, with no tracks loaded and the cursor on the first
// track.
//
// Parameters:
//   - playlist: the playlist's row.
//   - deps: the controller that plays the playlist, how its calls run, the clock and which tracks
//     cannot play.
//
// Returns:
//   - *openPlaylist: the detail's state.
func newDetail(playlist *media.Album, deps *Deps) *openPlaylist {
	return &openPlaylist{
		list: detail.List{
			Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
		},
		ctrl:      deps.Ctrl,
		call:      deps.Call,
		album:     *playlist,
		entries:   nil,
		origins:   nil,
		favorites: nil,
		plays:     library.Plays{Plays: nil, Found: nil},
		now:       deps.Now,
		gone:      deps.Gone,
	}
}

// addAlbum appends every track of the playlist that can play to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded or none can play.
func (s *openPlaylist) addAlbum() tea.Cmd {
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
func (s *openPlaylist) addTrack() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	items, ctrl := s.trackQueue()[s.list.Pos.Cursor:s.list.Pos.Cursor+1], s.ctrl
	if s.list.Pos.Cursor < len(s.entries) && s.entries[s.list.Pos.Cursor].Availability != availability.Available {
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

// key handles a key press of the playlist detail. Enter plays the playlist from the track under
// the cursor. a adds that track to the queue, and A adds the whole playlist. Esc goes back to the
// list of playlists, and the list keys move the cursor. Every other key is the caller's, such as
// the playback keys and the tab keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the play command or an [albumdetail.BackMsg],
//     or nil.
//   - bool: whether the key was the detail's to handle.
func (s *openPlaylist) key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.addTrack(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	case keymap.Esc:
		return detail.Back, true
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
//   - bool: whether the answer belonged to the open playlist and its generation, so the caller
//     reports it as the source's status.
func (s *openPlaylist) land(msg *tracksMsg) bool {
	if msg.gen != s.list.Gen || msg.key != s.album.Source || msg.ref != s.album.Ref {
		return false
	}

	s.list.Land(msg.tracks, msg.err)

	s.entries = slices.Clone(msg.entries)
	s.favorites = slices.Clone(msg.favorites)
	s.plays = library.Plays{Plays: slices.Clone(msg.plays.Plays), Found: slices.Clone(msg.plays.Found)}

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
//   - tea.Cmd: the command, which delivers a tracksMsg.
func (s *openPlaylist) load(ctx context.Context, gen uint64, loader tracksLoader) tea.Cmd {
	s.start(gen)

	return loadTracks(ctx, gen, loader, &s.album)
}

// play replaces the queue with the playlist and plays it from the track under the cursor. A gofi
// playlist's detail queues the entries that can still play, from the one under the cursor or the
// first after it that can. Another playlist's detail leaves out the tracks its source found
// cannot play the same way, so playing it runs nothing for them. Enter on a SoundCloud track that
// does not play in full plays nothing.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded, or when no entry from the
//     cursor on can play.
func (s *openPlaylist) play() tea.Cmd {
	if len(s.list.Tracks) == 0 || s.heldBack() {
		return nil
	}

	items, start := s.queueFrom(s.list.Pos.Cursor)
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

// queue returns the queue items that play the detail's tracks. For a playlist, they are the
// tracks its source does not know to be unavailable, as [playback.ListQueue] makes them. For one
// of gofi's own playlists, they are the entries that can still play, as they are. For Favorites
// or Recently played, they are the tracks that can play.
//
// Returns:
//   - []playback.Item: the items, in order.
func (s *openPlaylist) queue() []playback.Item {
	items, _ := s.queueFrom(0)

	return items
}

// queueFrom returns the queue that plays the detail's rows from one of them, as
// [playback.QueueFrom] makes it. For one of gofi's own playlists, it holds the entries that can
// still play, as they are. For Favorites or Recently played, it holds the tracks that can play.
// For another playlist, it holds the tracks its source does not know to be unavailable, as
// [playback.ListQueue] makes them.
//
// Parameters:
//   - from: the row to play from.
//
// Returns:
//   - []playback.Item: the items that can play.
//   - int: the index of the item to play first, len of the items when no row from from on can
//     play.
func (s *openPlaylist) queueFrom(from int) ([]playback.Item, int) {
	switch {
	case s.builtin() != "":
		return playback.QueueFrom(len(s.list.Tracks), s.builtinItem, from)
	case s.entries != nil:
		return playback.QueueFrom(len(s.entries), func(at int) (playback.Item, bool) {
			return s.entries[at].Item, s.entries[at].Availability == availability.Available
		}, from)
	default:
		items := s.trackQueue()

		return playback.QueueFrom(len(items), func(at int) (playback.Item, bool) {
			return items[at], at >= len(s.list.Tracks) || !isGone(s.gone, &s.list.Tracks[at])
		}, from)
	}
}

// start readies the detail for tracks asked for in a generation. It drops the tracks, entries,
// favorites and plays loaded so far, so the detail shows its loading row until the answer lands.
// It puts the cursor on the first track.
//
// Parameters:
//   - gen: the generation, which the answer must carry to land.
func (s *openPlaylist) start(gen uint64) {
	s.list.Start(gen)

	s.entries, s.favorites, s.plays = nil, nil, library.Plays{Plays: nil, Found: nil}
}

// trackQueue returns one queue item per track of the detail, in order, whether it can play or
// not. A playlist's items are as [playback.ListQueue] makes them. An entry of one of gofi's own
// playlists is its own item, as it is.
//
// Returns:
//   - []playback.Item: one item per track.
func (s *openPlaylist) trackQueue() []playback.Item {
	if s.entries == nil {
		return playback.ListQueue(s.list.Tracks, originOf(&s.album))
	}

	items := make([]playback.Item, 0, len(s.entries))
	for i := range s.entries {
		items = append(items, s.entries[i].Item)
	}

	return items
}

// loadTracks returns the command that loads the tracks of a playlist. The command holds copies of
// everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - loader: lists the tracks of a playlist of the playlist's source.
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the command, which delivers a tracksMsg.
func loadTracks(ctx context.Context, gen uint64, loader tracksLoader, playlist *media.Album) tea.Cmd {
	key, ref := playlist.Source, playlist.Ref

	return func() tea.Msg {
		msg := emptyTracks(key, ref, gen)

		tracks, err := loader(ctx, ref)
		if err != nil {
			msg.err = fmt.Errorf("load album: %w", err)

			return msg
		}

		msg.tracks = tracks

		return msg
	}
}

// emptyTracks returns the answer for a playlist's tracks that holds none yet.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - ref: the Ref of the playlist.
//   - gen: the generation the tracks were asked for in.
//
// Returns:
//   - tracksMsg: the answer.
func emptyTracks(key, ref string, gen uint64) tracksMsg {
	return tracksMsg{
		err: nil, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
		plays: library.Plays{Plays: nil, Found: nil}, gen: gen,
	}
}

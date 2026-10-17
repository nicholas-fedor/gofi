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
)

// albumTracksLoader lists the tracks of an album in disc and track order, as [sources.Browser.AlbumTracks] does.
type albumTracksLoader func(ctx context.Context, album string) ([]sources.Track, error)

// albumDetailState is the state of the album detail view: one album, its tracks once they load,
// and the cursor on them, or one playlist and its videos. The tracks load under a generation, so
// an answer for an album that is no longer open, or one asked for before a refresh, is dropped.
type albumDetailState struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// ctrl plays the album and adds to the queue.
	ctrl Controls
	// call runs the controller calls outside the update loop.
	call callFunc
	// tracks are the album's playable tracks in disc and track order, once they have loaded, or
	// a playlist's tracks in playlist order.
	tracks []sources.Track
	// entries are the entries of one of gofi's own playlists, one per track, each with whether it
	// can still play, or nil for any other album or playlist.
	entries []playlists.Entry
	// origins name the source of each entry of one of gofi's own playlists, or of each row of
	// Favorites or Recently played, or why it cannot play, as entryOrigins gives them, or are nil
	// for any other album or playlist.
	origins []string
	// favorites are the favorites the Favorites detail lists, one per track, or nil for any other
	// detail.
	favorites []favorites.Favorite
	// plays are the plays the Recently played detail lists, one per track, with whether each can
	// still play, or none for any other detail.
	plays heardPlays
	// now reads the clock, which the Recently played detail's Played column counts from.
	now func() time.Time
	// gone reports which of a playlist's tracks their source found cannot play, or is nil.
	gone goneFunc
	// album is the album the view shows.
	album sources.Album
	// pos is the cursor and the first visible track.
	pos paging.Position
	// rows is how many tracks fit in the panel, or 0 until resize gives the panel height.
	rows int
	// gen is the generation the tracks were last asked for in.
	gen uint64
	// loaded reports whether the tracks have arrived, so an empty album is told from one that is
	// still loading.
	loaded bool
	// playlist reports whether the view shows a playlist, whose row album holds, and its videos.
	playlist bool
}

// albumTracksMsg delivers the tracks of the album the album detail view asked for, or why they
// could not be loaded.
type albumTracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the album's source, for the source's status.
	key string
	// ref is the Ref of the album.
	ref string
	// tracks are the album's tracks.
	tracks []sources.Track
	// entries are the entries of one of gofi's own playlists, one per track, or nil.
	entries []playlists.Entry
	// favorites are the favorites of the Favorites detail, one per track, or nil.
	favorites []favorites.Favorite
	// plays are the plays of the Recently played detail, one per track, or none.
	plays heardPlays
	// gen is the generation the tracks were asked for in.
	gen uint64
	// playlist reports whether the tracks are a playlist's, for the Playlists view's detail.
	playlist bool
}

// albumBackMsg asks the parent to close the album detail view and show the album list again.
type albumBackMsg struct{}

// newAlbumDetail returns the album detail view of album, with no tracks loaded and the cursor
// on the first track.
//
// Parameters:
//   - album: the album to show.
//   - ctrl: the controller that plays the album and adds to the queue.
//   - call: runs the controller calls outside the update loop, such as [Model.call].
//
// Returns:
//   - *albumDetailState: the view's state.
func newAlbumDetail(album *sources.Album, ctrl Controls, call callFunc) *albumDetailState {
	return &albumDetailState{
		err:       nil,
		ctrl:      ctrl,
		call:      call,
		album:     *album,
		tracks:    nil,
		entries:   nil,
		origins:   nil,
		favorites: nil,
		plays:     heardPlays{plays: nil, found: nil},
		now:       time.Now,
		gone:      nil,
		pos:       paging.Position{Cursor: 0, Offset: 0},
		rows:      0,
		gen:       0,
		loaded:    false,
		playlist:  false,
	}
}

// addAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded or none can play.
func (s *albumDetailState) addAlbum() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, ctrl := s.queue(), s.ctrl
	if len(items) == 0 {
		return nil
	}

	return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// addTrack appends the track under the cursor to the queue, unless it is an entry of one of
// gofi's own playlists that can no longer play.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *albumDetailState) addTrack() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, ctrl := s.trackQueue()[s.pos.Cursor:s.pos.Cursor+1], s.ctrl
	if s.pos.Cursor < len(s.entries) && s.entries[s.pos.Cursor].Availability != playlists.Available {
		return nil
	}

	if s.playlist && isGone(s.gone, &s.tracks[s.pos.Cursor]) {
		return nil
	}

	if s.builtin() != "" {
		item, ok := s.builtinItem(s.pos.Cursor)
		if !ok {
			return nil
		}

		items = []playback.Item{item}
	}

	return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// key handles a key press of the album detail view: enter plays the album from the track under
// the cursor, a adds that track to the queue, A adds the whole album, esc goes back to the album
// list, and the list keys move the cursor. Every other key is the parent's, such as the
// playback keys and the tab keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, such as the play command or an albumBackMsg, or nil.
//   - bool: whether the key was the view's to handle.
func (s *albumDetailState) key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.addTrack(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(), true
	case keymap.Esc:
		return func() tea.Msg { return albumBackMsg{} }, true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.pos.Cursor = paging.Moved(s.pos.Cursor, len(s.tracks), s.rows, key)
		s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, len(s.tracks))

		return nil, true
	}
}

// land stores the tracks of the open album or playlist. An answer for another album or
// playlist, or from an older generation, is dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
//
// Returns:
//   - bool: whether the answer belonged to the open album and its generation, so the parent
//     reports it as the source's status.
func (s *albumDetailState) land(msg *albumTracksMsg) bool {
	if msg.gen != s.gen || msg.key != s.album.Source || msg.ref != s.album.Ref || msg.playlist != s.playlist {
		return false
	}

	s.err = msg.err
	s.tracks = slices.Clone(msg.tracks)
	s.entries = slices.Clone(msg.entries)
	s.favorites = slices.Clone(msg.favorites)
	s.plays = heardPlays{plays: slices.Clone(msg.plays.plays), found: slices.Clone(msg.plays.found)}
	s.loaded = msg.err == nil
	s.pos.Cursor = max(min(s.pos.Cursor, len(s.tracks)-1), 0)

	return true
}

// load asks for the album's tracks in a generation. It drops the tracks loaded so far, so the
// view shows its loading row until the answer lands.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer must carry to land.
//   - loader: lists the tracks of an album of the album's source.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg.
func (s *albumDetailState) load(ctx context.Context, gen uint64, loader albumTracksLoader) tea.Cmd {
	s.start(gen)

	return loadAlbumTracks(ctx, gen, loader, &s.album, s.playlist)
}

// play replaces the queue with the album and plays it from the track under the cursor. A gofi
// playlist's detail queues the entries that can still play, from the one under the cursor or the
// first after it that can, and another playlist's detail leaves out the tracks its source found
// cannot play the same way, so playing it runs nothing for them. Enter on a SoundCloud track that
// does not play in full plays nothing.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded, or when no entry from the
//     cursor on can play.
func (s *albumDetailState) play() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, start, ctrl := s.queue(), s.pos.Cursor, s.ctrl
	if s.heldBack() {
		return nil
	}

	switch {
	case s.entries != nil:
		items, start = ownQueue(s.entries, s.pos.Cursor)
	case s.builtin() != "":
		items, start = s.builtinStart(s.pos.Cursor)
	case s.playlist:
		items, start = availableQueue(s.trackQueue(), s.tracks, s.pos.Cursor, s.gone)
	default:
		// An album plays from the track under the cursor.
	}

	if start >= len(items) {
		return nil
	}

	return s.call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// queue returns the queue items that play the view's tracks: an album's, as [sources.QueueItems] makes
// them, a playlist's that its source does not know to be unavailable, as playlistQueue makes
// them, the entries of one of gofi's own playlists
// that can still play, as they are, or the tracks of Favorites or Recently played that can.
//
// Returns:
//   - []playback.Item: the items, in order.
func (s *albumDetailState) queue() []playback.Item {
	if s.builtin() != "" {
		items, _ := s.builtinStart(0)

		return items
	}

	if s.entries != nil {
		items, _ := ownQueue(s.entries, 0)

		return items
	}

	if s.playlist {
		items, _ := availableQueue(s.trackQueue(), s.tracks, 0, s.gone)

		return items
	}

	return s.trackQueue()
}

// resize fits the track list to the height of the panel the view draws in.
//
// Parameters:
//   - height: the panel height in rows, including its border.
func (s *albumDetailState) resize(height int) {
	s.rows = detailTrackRows(height)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, len(s.tracks))
}

// start readies the view for tracks asked for in a generation: it drops the tracks loaded so far,
// so the view shows its loading row until the answer lands, and puts the cursor on the first
// track.
//
// Parameters:
//   - gen: the generation, which the answer must carry to land.
func (s *albumDetailState) start(gen uint64) {
	s.gen = gen
	s.err, s.tracks, s.entries, s.loaded = nil, nil, nil, false
	s.favorites, s.plays = nil, heardPlays{plays: nil, found: nil}
	s.pos = paging.Position{Cursor: 0, Offset: 0}
}

// trackQueue returns one queue item per track of the view, in order: an album's, as [sources.QueueItems]
// makes them, a playlist's, as playlistQueue makes them, or an entry's of one of gofi's own
// playlists, as it is, whether it can play or not.
//
// Returns:
//   - []playback.Item: one item per track.
func (s *albumDetailState) trackQueue() []playback.Item {
	switch {
	case s.entries != nil:
		items := make([]playback.Item, 0, len(s.entries))
		for i := range s.entries {
			items = append(items, s.entries[i].Item)
		}

		return items
	case s.playlist:
		return playlistQueue(s.tracks, playlistOrigin(&s.album))
	default:
		return sources.QueueItems(s.tracks)
	}
}

// loadAlbumTracks returns the command that loads the tracks of album. The command holds copies
// of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - loader: lists the tracks of an album of the album's source.
//   - album: the album.
//   - playlist: whether the album is a playlist's row, for the Playlists view's detail.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg.
func loadAlbumTracks(
	ctx context.Context, gen uint64, loader albumTracksLoader, album *sources.Album, playlist bool,
) tea.Cmd {
	key, ref := album.Source, album.Ref

	return func() tea.Msg {
		msg := albumTracksMsg{
			err: nil, key: key, ref: ref, tracks: nil, entries: nil, favorites: nil,
			plays: heardPlays{plays: nil, found: nil}, gen: gen, playlist: playlist,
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

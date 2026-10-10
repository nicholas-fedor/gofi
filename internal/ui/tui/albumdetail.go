// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// albumTracksLoader lists the tracks of an album in disc and track order, as
// [sources.Browser.AlbumTracks] does.
type albumTracksLoader func(ctx context.Context, album string) ([]sources.Track, error)

// albumDetailState is the state of the album detail view: one album, its tracks once they load,
// and the cursor on them. The tracks load under a generation, so an answer for an album that is
// no longer open, or one asked for before a refresh, is dropped.
type albumDetailState struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// ctrl plays the album and adds to the queue.
	ctrl Controls
	// call runs the controller calls outside the update loop.
	call callFunc
	// tracks are the album's playable tracks in disc and track order, once they have loaded.
	tracks []sources.Track
	// album is the album the view shows.
	album sources.Album
	// pos is the cursor and the first visible track.
	pos list
	// rows is how many tracks fit in the panel, or 0 until resize gives the panel height.
	rows int
	// gen is the generation the tracks were last asked for in.
	gen uint64
	// loaded reports whether the tracks have arrived, so an empty album is told from one that is
	// still loading.
	loaded bool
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
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// albumBackMsg asks the parent to close the album detail view and show the album list again.
type albumBackMsg struct{}

// Keys of the album detail view, from the keymap board's LISTS section.
const (
	// detailAddTrackKey adds the track under the cursor to the queue.
	detailAddTrackKey = "a"
	// detailAddAlbumKey adds the whole album to the queue.
	detailAddAlbumKey = "A"
	// detailAddAlbumShiftKey is detailAddAlbumKey as a terminal reports it without its text.
	detailAddAlbumShiftKey = "shift+a"
)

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
		err:    nil,
		ctrl:   ctrl,
		call:   call,
		album:  *album,
		tracks: nil,
		pos:    list{cursor: 0, offset: 0},
		rows:   0,
		gen:    0,
		loaded: false,
	}
}

// addAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *albumDetailState) addAlbum() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, ctrl := detailItems(s.tracks), s.ctrl

	return s.call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// addTrack appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *albumDetailState) addTrack() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, ctrl := []playback.Item{s.tracks[s.pos.cursor].Item()}, s.ctrl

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
	case enterKey:
		return s.play(), true
	case detailAddTrackKey:
		return s.addTrack(), true
	case detailAddAlbumKey, detailAddAlbumShiftKey:
		return s.addAlbum(), true
	case escKey:
		return func() tea.Msg { return albumBackMsg{} }, true
	default:
		if !listMoves(key) {
			return nil, false
		}

		s.pos.cursor = moved(s.pos.cursor, len(s.tracks), s.rows, key)
		s.pos.offset = scrolled(s.pos.offset, s.pos.cursor, s.rows)

		return nil, true
	}
}

// land stores the tracks of the open album. An answer for another album, or from an older
// generation, is dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
//
// Returns:
//   - bool: whether the answer belonged to the open album and its generation, so the parent
//     reports it as the source's status.
func (s *albumDetailState) land(msg *albumTracksMsg) bool {
	if msg.gen != s.gen || msg.key != s.album.Source || msg.ref != s.album.Ref {
		return false
	}

	s.err = msg.err
	s.tracks = slices.Clone(msg.tracks)
	s.loaded = msg.err == nil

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
	s.gen = gen
	s.err, s.tracks, s.loaded = nil, nil, false
	s.pos = list{cursor: 0, offset: 0}

	return loadAlbumTracks(ctx, gen, loader, &s.album)
}

// play replaces the queue with the album and plays it from the track under the cursor.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded.
func (s *albumDetailState) play() tea.Cmd {
	if len(s.tracks) == 0 {
		return nil
	}

	items, start, ctrl := detailItems(s.tracks), s.pos.cursor, s.ctrl

	return s.call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// resize fits the track list to the height of the panel the view draws in.
//
// Parameters:
//   - height: the panel height in rows, including its border.
func (s *albumDetailState) resize(height int) {
	s.rows = detailTrackRows(height)
	s.pos.offset = scrolled(s.pos.offset, s.pos.cursor, s.rows)
}

// loadAlbumTracks returns the command that loads the tracks of album. The command holds copies
// of everything it needs, so it can run on any goroutine.
//
// Parameters:
//   - ctx: the generation's context, which bounds the request.
//   - gen: the generation, which the answer carries.
//   - loader: lists the tracks of an album of the album's source.
//   - album: the album.
//
// Returns:
//   - tea.Cmd: the command, which delivers an albumTracksMsg.
func loadAlbumTracks(ctx context.Context, gen uint64, loader albumTracksLoader, album *sources.Album) tea.Cmd {
	key, ref := album.Source, album.Ref

	return func() tea.Msg {
		tracks, err := loader(ctx, ref)
		if err != nil {
			return albumTracksMsg{err: fmt.Errorf("load album: %w", err), key: key, ref: ref, tracks: nil, gen: gen}
		}

		return albumTracksMsg{err: nil, key: key, ref: ref, tracks: tracks, gen: gen}
	}
}

// detailItems returns the queue items that play tracks, in order.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []playback.Item: one item per track.
func detailItems(tracks []sources.Track) []playback.Item {
	items := make([]playback.Item, 0, len(tracks))
	for i := range tracks {
		items = append(items, tracks[i].Item())
	}

	return items
}

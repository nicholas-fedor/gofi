// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// albumDetail is the album detail the Albums view shows in place of its list: one album's cover,
// title, artist and meta row above its tracks, which load from the active source under the
// lineup's generation.
type albumDetail struct {
	// album is the album.
	album media.Album
	// list holds the album's tracks, the cursor and the scroll position.
	list detail.List
}

// detailTracksMsg delivers the tracks of the album the detail asked for, or why they could not
// be loaded.
type detailTracksMsg struct {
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

// CloseDetail closes the album detail, which shows the list or the grid again.
func (s *State) CloseDetail() {
	s.detail = nil
}

// Detail returns the album the detail shows.
//
// Returns:
//   - media.Album: the album.
//   - bool: whether the detail shows.
func (s *State) Detail() (media.Album, bool) {
	if s.detail == nil {
		return media.Album{}, false
	}

	return s.detail.album, true
}

// DetailTracks returns the tracks of the album the detail shows that have loaded.
//
// Returns:
//   - []media.Track: the tracks, in order, or nil while no detail shows.
func (s *State) DetailTracks() []media.Track {
	if s.detail == nil {
		return nil
	}

	return s.detail.list.Tracks
}

// OpenDetail shows the album detail of an album of the active source in place of the list, and
// asks the source for its tracks.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when there is no active source.
func (s *State) OpenDetail(album *media.Album) tea.Cmd {
	s.detail = &albumDetail{
		album: *album,
		list: detail.List{
			Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
		},
	}

	s.detail.list.Resize(s.height)

	return s.loadDetail()
}

// detailAdd appends items to the queue.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - tea.Cmd: the add command.
func (s *State) detailAdd(items []playback.Item) tea.Cmd {
	player := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error {
		err := player.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// detailAddAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *State) detailAddAlbum() tea.Cmd {
	if len(s.detail.list.Tracks) == 0 {
		return nil
	}

	return s.detailAdd(playback.QueueOf(s.detail.list.Tracks))
}

// detailAddTrack appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *State) detailAddTrack() tea.Cmd {
	if len(s.detail.list.Tracks) == 0 {
		return nil
	}

	at := s.detail.list.Pos.Cursor

	return s.detailAdd(playback.QueueOf(s.detail.list.Tracks)[at : at+1])
}

// detailPlay replaces the queue with the album and plays it from the track under the cursor.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded.
func (s *State) detailPlay() tea.Cmd {
	if len(s.detail.list.Tracks) == 0 {
		return nil
	}

	items, start, player := playback.QueueOf(s.detail.list.Tracks), s.detail.list.Pos.Cursor, s.rt.Player

	return s.rt.Call(func(ctx context.Context) error {
		err := player.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// landDetail stores the tracks of the open album and reports how they loaded to the lineup. An
// answer for another album, from an older generation, or for a detail that has closed is dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landDetail(msg *detailTracksMsg) {
	open := s.detail
	if open == nil || msg.gen != open.list.Gen || msg.key != open.album.Source || msg.ref != open.album.Ref {
		return
	}

	open.list.Land(msg.tracks, msg.err)
	s.rt.Lineup.Report(msg.gen, msg.key, msg.err)
}

// loadDetail asks the active source for the tracks of the open album under the current
// generation, unless they were asked for in it already.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when no detail shows, no source is
//     active, or the tracks were asked for in this generation.
func (s *State) loadDetail() tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if s.detail == nil || !ok {
		return nil
	}

	ctx, gen := s.rt.Lineup.Generation()
	if s.detail.list.Gen == gen {
		return nil
	}

	key, ref, browser := s.detail.album.Source, s.detail.album.Ref, src.Browser

	s.detail.list.Start(gen)

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return detailTracksMsg{err: fmt.Errorf("load album: %w", err), key: key, ref: ref, tracks: nil, gen: gen}
		}

		return detailTracksMsg{err: nil, key: key, ref: ref, tracks: tracks, gen: gen}
	}
}

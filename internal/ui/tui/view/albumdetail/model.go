// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"context"
	"fmt"
	"iter"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// Lineup is the part of the source set the album detail loads under: the generation of the
// active source's requests, and the status the outcome of a request gives a source.
type Lineup interface {
	// Generation returns the context and number of the current generation.
	Generation() (context.Context, uint64)
	// Report sets the status of a source from the outcome of a call made in a generation.
	Report(gen uint64, key string, err error)
}

// Controls is the part of the playback controller the album detail's keys and buttons drive.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []playback.Item) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// Deps is what the album detail loads under and drives outside itself.
type Deps struct {
	// Lineup holds the generation of the active source's requests and takes the outcome of the
	// album's.
	Lineup Lineup
	// Ctrl receives the play and add commands.
	Ctrl Controls
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// Log receives the failures to load the album's tracks.
	Log *zerolog.Logger
}

// State is the state of the album detail: one album, its tracks once they load, and the cursor
// on them. The tracks load under the source set's generation, so an answer for another album, or
// one asked for before a refresh, is dropped.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// deps is what the detail loads under and drives.
	deps Deps
	// album is the album the detail shows.
	album media.Album
	// list is the album's tracks and the cursor on them.
	list detail.List
}

// New returns the album detail of an album, with no tracks loaded and the cursor on the first
// track.
//
// Parameters:
//   - album: the album to show.
//   - deps: the source set the tracks load under, the controller the keys drive, how its calls
//     run, and where the failures to load go.
//
// Returns:
//   - *State: the detail.
func New(album *media.Album, deps Deps) *State {
	return &State{
		deps:  deps,
		album: *album,
		list: detail.List{
			Err: nil, Tracks: nil, Pos: paging.Position{Cursor: 0, Offset: 0}, Rows: 0, Gen: 0, Loaded: false,
		},
	}
}

// Album returns the album the detail shows.
//
// Returns:
//   - media.Album: the album.
func (s *State) Album() media.Album {
	return s.album
}

// Cursor returns where the cursor is among the album's tracks.
//
// Returns:
//   - int: the cursor's track.
func (s *State) Cursor() int {
	return s.list.Pos.Cursor
}

// Focused returns the track under the cursor.
//
// Returns:
//   - media.Track: the track.
//   - bool: whether the cursor is on a loaded track.
func (s *State) Focused() (media.Track, bool) {
	if s.list.Pos.Cursor >= len(s.list.Tracks) {
		return media.Track{}, false
	}

	return s.list.Tracks[s.list.Pos.Cursor], true
}

// Load asks the album's source for its tracks under the source set's current generation, so a
// source switch cancels the request. It drops the tracks loaded so far, so the detail shows its
// loading row until the answer lands.
//
// Parameters:
//   - browser: the browser of the album's source.
//
// Returns:
//   - tea.Cmd: the command, which delivers the tracks to Update.
func (s *State) Load(browser source.Browser) tea.Cmd {
	ctx, gen := s.deps.Lineup.Generation()
	key, ref := s.album.Source, s.album.Ref

	s.list.Start(gen)

	return func() tea.Msg {
		tracks, err := browser.AlbumTracks(ctx, ref)
		if err != nil {
			return tracksMsg{err: fmt.Errorf("load album: %w", err), key: key, ref: ref, tracks: nil, gen: gen}
		}

		return tracksMsg{err: nil, key: key, ref: ref, tracks: tracks, gen: gen}
	}
}

// Resize fits the track list to the height of the panel the detail draws in.
//
// Parameters:
//   - height: the panel height in rows, including its border.
func (s *State) Resize(height int) {
	s.list.Resize(height)
}

// Tracks returns the album's tracks that have loaded.
//
// Returns:
//   - [iter.Seq][media.Track]: the tracks, in disc and track order.
func (s *State) Tracks() iter.Seq[media.Track] {
	return slices.Values(s.list.Tracks)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// Action is what the caller does with the tracks of an album or a playlist a search found.
type Action int

// AlbumAskMsg asks the caller to load the tracks of an album a search found from the album's own
// source, which need not be the active one, and play them or add them to the queue.
type AlbumAskMsg struct {
	// Album is the album, whose Source and Ref load its tracks.
	Album sources.Album
	// Action is what to do with its tracks.
	Action Action
}

// PlaylistAskMsg asks the caller to load the tracks or videos of a playlist a search found from
// the playlist's own source, which need not be the active one, and play them or add them to the
// queue.
type PlaylistAskMsg struct {
	// Playlist is the playlist, whose Source and Ref load its tracks.
	Playlist sources.Playlist
	// Action is what to do with its tracks.
	Action Action
}

// ArtistAskMsg asks the caller to open an artist's albums, with the view hidden but its results
// kept, so the caller can show them again.
type ArtistAskMsg struct {
	// Artist is the artist, whose Source and Ref list their albums.
	Artist sources.Artist
}

// ClosedMsg tells the caller the view closed and ended its search, so the view under it can load
// what it shows.
type ClosedMsg struct{}

// tickMsg starts the search of a generation, once typing has paused.
type tickMsg struct {
	// gen is the generation the tick belongs to.
	gen uint64
}

// answerMsg delivers one source's answer to the search of a generation.
type answerMsg struct {
	// key is the Key of the source that answered.
	key string
	// answer is the source's answer.
	answer search.Answer
	// gen is the generation the search belongs to.
	gen uint64
}

// Actions on the tracks of an album or a playlist.
const (
	// ActionPlay replaces the queue with the tracks and plays the first.
	ActionPlay Action = iota + 1
	// ActionQueue appends the tracks to the queue.
	ActionQueue
)

// Update handles the messages of the Search view: the debounce ticks and the answers, which
// arrive whether the view shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the requests a tick starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		return tea.Batch(s.tick(msg)...), true
	case answerMsg:
		s.land(&msg)

		return nil, true
	default:
		return nil, false
	}
}

// land takes in one source's answer to the search. An answer to the current query sets the
// source's status in the source set, as a page of albums does, and its failure is logged. A
// canceled search says nothing about the source, and neither does one that ran out of time: a
// slow source may still be up, so a timeout is logged and the status stays as it was. Answers to
// an older query are dropped.
//
// Parameters:
//   - msg: the answer.
func (s *State) land(msg *answerMsg) {
	if msg.gen != s.gen {
		return
	}

	err := msg.answer.Err
	if !errors.Is(err, context.Canceled) {
		if !errors.Is(err, search.ErrTimedOut) {
			// The search has its own generations, so the report carries the source set's.
			_, gen := s.deps.Lineup.Generation()
			s.deps.Lineup.Report(gen, msg.key, err)
		}

		if err != nil {
			s.deps.Log.Warn().Err(err).Str("source", msg.key).Msg("could not search")
		}
	}

	s.answer(msg)
}

// ask returns the command that hands the caller a message asking it to do something.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, which delivers msg.
func ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

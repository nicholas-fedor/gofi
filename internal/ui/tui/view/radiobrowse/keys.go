// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Keys of Browse, from the keymap board.
const (
	// FilterKey opens the first filter's picker. Left and right move to the others.
	FilterKey = keymap.Find
	// SearchKey puts the focus in the search field.
	SearchKey = keymap.Search
)

// debounce is how long typing must pause before the search starts.
const debounce = 300 * time.Millisecond

// Key handles a key press of Browse while its search field does not have focus:
//   - the list keys move the cursor.
//   - enter plays the station under it.
//   - a adds it to the stations.
//   - ctrl+r asks the directory again.
//   - / puts the focus in the search field.
//   - f opens the tag picker, and ctrl+o the sort picker.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether Browse handled the key. Esc, the favorite key and the playback keys are left
//     to the caller.
func (s *State) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.add(), true
	case keymap.Refresh:
		return s.restart(), true
	case SearchKey:
		s.typing = true

		return nil, true
	case FilterKey:
		return s.openPicker(PickTag), true
	case keymap.SortMenu:
		return s.openPicker(PickSort), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		return s.move(key), true
	}
}

// Paste puts pasted text into the search field, which starts the search once typing pauses.
//
// Parameters:
//   - text: the text, on one line.
//
// Returns:
//   - tea.Cmd: the timer of the pause, or nil when the field does not have focus.
func (s *State) Paste(text string) tea.Cmd {
	if !s.typing {
		return nil
	}

	s.query.Insert(text)

	return s.pause()
}

// TypeKey handles a key press while the search field has focus. The field takes every key but
// ctrl+c, which the caller keeps. The text keys edit the search, which starts once typing pauses
// for 300 ms. Esc, enter, tab and down give the focus back to the list. Enter also starts the
// search at once.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the timer of the pause, the search, or nil.
func (s *State) TypeKey(key, text string) tea.Cmd {
	switch key {
	case keymap.Esc, keymap.NextFocus, keymap.Down:
		s.typing = false

		return nil
	case keymap.Enter:
		s.typing = false

		if s.query.Text() == s.asked {
			return nil
		}

		return s.restart()
	default:
		if s.query.CursorKey(key) || !s.query.Edit(key, text) {
			return nil
		}

		return s.pause()
	}
}

// add adds the station under the cursor to the stations, with what the directory lists of it.
//
// Returns:
//   - tea.Cmd: the add, which delivers an AddedMsg, or nil when no station is under the cursor
//     or nothing adds stations.
func (s *State) add() tea.Cmd {
	found, ok := s.Station()
	if !ok || s.deps.Adder == nil {
		return nil
	}

	entry, details := stations.Listed(&found)
	adder := s.deps.Adder

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		_, err := adder.AddStation(ctx, entry.Name, entry.URL, details)

		return AddedMsg{Err: err, Name: entry.Name}
	})
}

// pause starts the timer after an edit of the search text. Only the timer of the last edit
// starts the search.
//
// Returns:
//   - tea.Cmd: the timer, which delivers a tickMsg.
func (s *State) pause() tea.Cmd {
	s.typed++

	typed := s.typed

	return tea.Tick(debounce, func(time.Time) tea.Msg { return tickMsg{typed: typed} })
}

// play replaces the queue with the station under the cursor and plays it, as the Radio view's
// enter does. Its radio-browser.info ID is noted first, so its start tells the directory.
//
// Returns:
//   - tea.Cmd: the play, which reports its failure, or nil when no station is under the cursor.
func (s *State) play() tea.Cmd {
	found, ok := s.Station()
	if !ok {
		return nil
	}

	entry, details := stations.Listed(&found)
	item := stations.Item(entry.Name, entry.URL, details.Codec, details.Kbps)
	ctrl, noter, id := s.deps.Ctrl, s.deps.Noter, found.UUID

	return s.deps.Call(func(ctx context.Context) error {
		if noter != nil {
			noter.Note(item.Ref, id)
		}

		err := ctrl.Play(ctx, []playback.Item{item}, 0)
		if err != nil {
			return fmt.Errorf("play station: %w", err)
		}

		return nil
	})
}

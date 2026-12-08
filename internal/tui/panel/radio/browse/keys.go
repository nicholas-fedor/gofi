// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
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
func (s *Browser) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.play(), true
	case keymap.Add:
		return s.add(), true
	case keymap.Refresh:
		return s.restart(), true
	case keymap.Search:
		s.typing = true

		return nil, true
	case keymap.Filter:
		return s.openMenu(filters.PickTag), true
	case keymap.SortMenu:
		return s.openMenu(filters.PickSort), true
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
func (s *Browser) Paste(text string) tea.Cmd {
	if !s.typing {
		return nil
	}

	s.query.Insert(text)

	return s.pause()
}

// pick takes the entry of the open picker's menu at a place, such as for a click on the entry.
//
// It acts as enter does with the cursor on the entry.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - tea.Cmd: the query a new choice starts, or nil.
func (s *Browser) pick(index int) tea.Cmd {
	s.filters.Point(index)

	return s.PickKey(keymap.Enter)
}

// PickKey handles a key press while a picker's menu is open:
//   - the movement keys move the cursor.
//   - left and right open the picker beside it.
//   - enter takes the choice under the cursor.
//   - esc closes the menu, as the key that opened it does.
//
// The quit keys still quit, and every other key does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the query a new choice starts, the request for a list, tea.Quit, or nil.
func (s *Browser) PickKey(key string) tea.Cmd {
	kind := s.filters.Menu().Kind

	switch key {
	case keymap.Close, keymap.Quit:
		return tea.Quit
	case keymap.Left:
		return s.openMenu(kind.Step(-1))
	case keymap.Right:
		return s.openMenu(kind.Step(1))
	case keymap.Enter:
		if !s.filters.Choose() {
			return nil
		}

		return s.restart()
	case keymap.Esc, keymap.Find, keymap.SortMenu:
		s.filters.Close()
	default:
		if paging.Moves(key) {
			s.filters.Move(key)
		}
	}

	return nil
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
func (s *Browser) TypeKey(key, text string) tea.Cmd {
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
//   - tea.Cmd: the add, which delivers an addedMsg, or nil when no station is under the cursor
//     or nothing adds stations.
func (s *Browser) add() tea.Cmd {
	found, ok := s.Station()
	if !ok || s.adder == nil {
		return nil
	}

	entry, details := stations.Listed(&found)
	adder := s.adder

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		_, err := adder.AddStation(ctx, entry.Name, entry.URL, details)

		return addedMsg{Err: err, Name: entry.Name}
	})
}

// pause starts the timer after an edit of the search text. Only the timer of the last edit
// starts the search.
//
// Returns:
//   - tea.Cmd: the timer, which delivers a tickMsg.
func (s *Browser) pause() tea.Cmd {
	s.typed++

	typed := s.typed

	return tea.Tick(debounce, func(time.Time) tea.Msg { return tickMsg{typed: typed} })
}

// openMenu opens a picker's menu, which takes the focus from the search field.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request for the picker's list, which delivers a [filters.ListMsg], or nil.
func (s *Browser) openMenu(kind filters.Picker) tea.Cmd {
	s.typing = false

	return s.filters.Open(kind)
}

// play replaces the queue with the station under the cursor and plays it, as the Radio view's
// enter does. Its radio-browser.info ID is noted first, which lets its start be counted in the
// directory.
//
// Returns:
//   - tea.Cmd: the play, which reports its failure, or nil when no station is under the cursor.
func (s *Browser) play() tea.Cmd {
	found, ok := s.Station()
	if !ok {
		return nil
	}

	entry, details := stations.Listed(&found)
	item := stations.Item(entry.Name, entry.URL, details.Codec, details.Logo, details.Kbps)
	ctrl, noter, id := s.rt.Player, s.noter, found.UUID

	return s.rt.Call(func(ctx context.Context) error {
		if noter != nil {
			noter.Note(item.Ref, id)
		}

		err := ctrl.Play(ctx, []queue.Item{item}, 0)
		if err != nil {
			return fmt.Errorf("play station: %w", err)
		}

		return nil
	})
}

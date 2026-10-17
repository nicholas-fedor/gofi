// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Keys of Browse, from the keymap board.
const (
	// browseFilterKey opens the first filter's picker. Left and right move to the others.
	browseFilterKey = findKey
	// browseSearchKey puts the focus in the search field.
	browseSearchKey = searchOpenKey
)

// key handles a key press of Browse while its search field does not have focus: the list keys
// move the cursor, enter plays the station under it, a adds it to the stations, ctrl+r asks the
// directory again, / puts the focus in the search field, f opens the tag picker and ctrl+o the
// sort picker.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether Browse handled the key. Esc and the playback keys are left to the caller.
func (s *browseState) key(key string) (tea.Cmd, bool) {
	switch key {
	case enterKey:
		return s.play(), true
	case addKey:
		return s.add(), true
	case refreshKey:
		return s.restart(), true
	case browseSearchKey:
		s.typing = true

		return nil, true
	case browseFilterKey:
		return s.openPicker(pickTag), true
	case sortMenuKey:
		return s.openPicker(pickSort), true
	default:
		if !listMoves(key) {
			return nil, false
		}

		return s.move(key), true
	}
}

// typeKey handles a key press while the search field has focus. The field takes every key but
// ctrl+c: the text keys edit the search, which starts once typing pauses for browseDebounce, and
// esc, enter, tab and down give the focus back to the list, enter starting the search at once.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the timer of the pause, the search, or nil.
func (s *browseState) typeKey(key, text string) tea.Cmd {
	switch key {
	case escKey, nextPanelKey, downKey:
		s.typing = false

		return nil
	case enterKey:
		s.typing = false

		if s.query.text() == s.asked {
			return nil
		}

		return s.restart()
	default:
		if s.query.cursorKey(key) || !s.query.edit(key, text) {
			return nil
		}

		return s.pause()
	}
}

// paste puts pasted text into the search field, which starts the search once typing pauses.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the timer of the pause, or nil when the field does not have focus.
func (s *browseState) paste(text string) tea.Cmd {
	if !s.typing {
		return nil
	}

	s.query.insert(text)

	return s.pause()
}

// add adds the station under the cursor to the stations, with what the directory lists of it.
//
// Returns:
//   - tea.Cmd: the add, which delivers a browseAddedMsg, or nil when no station is under the
//     cursor or nothing adds stations.
func (s *browseState) add() tea.Cmd {
	found, ok := s.station()
	if !ok || s.finder.adder == nil {
		return nil
	}

	entry, details := stations.Listed(&found)
	adder := s.finder.adder

	return s.run(func(ctx context.Context) tea.Msg {
		return browseAddedMsg{err: adder.AddStation(ctx, entry.Name, entry.URL, details), name: entry.Name}
	})
}

// pause starts the timer after an edit of the search text. Only the timer of the last edit
// starts the search.
//
// Returns:
//   - tea.Cmd: the timer, which delivers a browseTickMsg.
func (s *browseState) pause() tea.Cmd {
	s.typed++

	typed := s.typed

	return tea.Tick(browseDebounce, func(time.Time) tea.Msg { return browseTickMsg{typed: typed} })
}

// play replaces the queue with the station under the cursor and plays it, as the Radio view's
// enter does. Its radio-browser.info ID is noted first, so its start tells the directory.
//
// Returns:
//   - tea.Cmd: the play, which delivers an errMsg when it fails, or nil when no station is under
//     the cursor.
func (s *browseState) play() tea.Cmd {
	found, ok := s.station()
	if !ok {
		return nil
	}

	entry, details := stations.Listed(&found)
	item := stationItem(entry.Name, entry.URL, details.Codec, details.Kbps)
	player, noter, id := s.player, s.finder.noter, found.UUID

	return s.run(func(ctx context.Context) tea.Msg {
		if noter != nil {
			noter.Note(item.Ref, id)
		}

		err := player.Play(ctx, []playback.Item{item}, 0)
		if err != nil {
			return errMsg{err: fmt.Errorf("play station: %w", err)}
		}

		return nil
	})
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// Keys that open the Search view and change its scope.
const (
	// searchOpenKey opens the Search view from any view of the compact and full layouts. In the
	// results it moves focus back to the input.
	searchOpenKey = "/"
	// seeAllKey scopes a search of every source to the source of the group under the cursor, as
	// the group's see all › offers. The arrow points the way the › does.
	seeAllKey = rightKey
	// allSourcesKey scopes a search of one source back to every source in search.
	allSourcesKey = leftKey
)

// searchMsg handles the messages of the Search view: the debounce ticks and the answers, which
// arrive whether the view shows or not, and the keys and pastes it takes while it shows.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Search view's to handle.
func (m *Model) searchMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case searchTickMsg:
		return tea.Batch(m.view.search.tick(msg)...), true
	case searchAnswerMsg:
		m.landAnswer(&msg)

		return nil, true
	case tea.PasteMsg:
		if !m.view.searching || !m.view.typing {
			return m.radioPaste(msg.Content), true
		}

		return m.view.search.insert(flatten(msg.Content)), true
	case tea.KeyPressMsg:
		if !m.view.searching {
			return nil, false
		}

		return m.searchKey(msg), true
	default:
		return nil, false
	}
}

// landAnswer takes in one source's answer to the search. An answer to the current query sets
// the source's status, as a page of albums does, and its failure is logged. A canceled search
// says nothing about the source, and neither does one that ran out of time: a slow source may
// still be up, so a timeout is logged and the status stays as it was. Answers to an older query
// are dropped.
//
// Parameters:
//   - msg: the answer.
func (m *Model) landAnswer(msg *searchAnswerMsg) {
	state := m.view.search
	if msg.gen != state.gen {
		return
	}

	err := msg.answer.Err
	if !errors.Is(err, context.Canceled) {
		if !errors.Is(err, search.ErrTimedOut) {
			// The search has its own generations, so the report carries the source set's.
			_, gen := m.lineup.generation()
			m.lineup.report(gen, msg.key, err)
		}

		if err != nil {
			m.log.Warn().Err(err).Str("source", msg.key).Msg("could not search")
		}
	}

	state.answer(msg)
}

// openSearch shows the Search view over the open tab, with the input in focus.
func (m *Model) openSearch() {
	m.view.searching, m.view.typing = true, true
	m.view.search.resize(searchRows(m.height))
}

// closeSearch stops the search and goes back to the tab the Search view showed over.
//
// Returns:
//   - tea.Cmd: the commands for the albums that tab may now show, or nil.
func (m *Model) closeSearch() tea.Cmd {
	m.endSearch()

	return m.loadAlbums()
}

// endSearch stops the search, so its late answers are dropped, ends a find, and hides the Search
// view.
func (m *Model) endSearch() {
	m.view.search.stop()
	m.view.search.endFind()

	m.view.searching, m.view.typing = false, false
}

// searchKey handles a key press while the Search view shows. Ctrl+c quits from either focus, and
// the Add to playlist menu takes every key while it is open.
//
// Parameters:
//   - msg: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) searchKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()

	switch {
	case m.view.addTo.open:
		return m.addToPress(key)
	case key == "ctrl+c":
		return tea.Quit
	case m.view.typing:
		return m.typeKey(key, msg.Text)
	default:
		return m.resultKey(key)
	}
}

// typeKey handles a key press while the search input has focus. Printable keys and backspace
// edit the query, and no global key fires. Down, tab and enter move focus to the results once
// there is a row to select. Esc closes the Search view.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the debounce of a changed query, the commands of closing the view, or nil.
func (m *Model) typeKey(key, text string) tea.Cmd {
	state := m.view.search

	switch key {
	case "esc":
		return m.closeSearch()
	case "backspace":
		return state.backspace()
	case downKey, nextPanelKey, enterKey:
		_, ok := state.selected()

		m.view.typing = !ok

		return nil
	case "space":
		return state.insert(" ")
	default:
		return state.insert(text)
	}
}

// resultKey handles a key press while the search results have focus: the keys of the keymap
// board's Search entry, the movement keys, and the scope keys. Esc, the search key and up on the
// first row move focus back to the input.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) resultKey(key string) tea.Cmd {
	state := m.view.search

	switch key {
	case "esc", searchOpenKey:
		m.view.typing = true
	case "up", "k":
		if state.atTop() {
			m.view.typing = true
		} else {
			state.move(key)
		}
	case "down", "j", "pgup", "pgdown", "home", "end", "g", "G":
		state.move(key)
	case "tab":
		state.nextGroup()
	case "[", "]", seeAllKey, allSourcesKey:
		return m.scopeKey(key)
	default:
		return m.resultAction(key)
	}

	return nil
}

// resultAction handles the keys of the results that act: enter and a, the favorite key, which
// marks or unmarks the artist, album or track under the cursor, the add to playlist key, which
// opens the Add to playlist menu for the album or track under it, the tab keys, which close the
// Search view, and the global keys that quit and drive playback. Ctrl+r and ctrl+s refresh and
// pick the source of the Albums tab, so they do nothing here.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) resultAction(key string) tea.Cmd {
	switch {
	case key == enterKey:
		return m.searchEnter()
	case key == "a":
		return m.searchAdd()
	case key == favoriteKey:
		return m.toggleFavorite()
	case key == addToKey, key == addToShiftKey:
		return m.openAddTo()
	case isTabKey(key):
		return tea.Batch(m.closeSearch(), m.browse(key))
	case passesSearch(key):
		return m.key(key)
	default:
		return nil
	}
}

// atTop reports whether the cursor is on the first row of the results, or there is no row, so
// that up leaves the results for the input.
//
// Returns:
//   - bool: whether no row is above the cursor.
func (s *searchState) atTop() bool {
	lines, at := s.frame(s.rows)
	items := itemLines(lines)

	return len(items) == 0 || at == items[0]
}

// holds reports whether the search holds a query and its results, so they can show again.
//
// Returns:
//   - bool: whether the search has a query.
func (s *searchState) holds() bool {
	return len(s.groups) > 0
}

// flatten turns the line breaks and other control characters of pasted text into spaces, so a
// paste stays on the one line of the search input.
//
// Parameters:
//   - text: the pasted text.
//
// Returns:
//   - string: the text with each control character replaced by a space.
func flatten(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, text)
}

// isTabKey reports whether a key opens a tab.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether key is the number of a tab.
func isTabKey(key string) bool {
	return slices.ContainsFunc(tabs(), func(each tab) bool { return each.key() == key })
}

// passesSearch reports whether a key keeps its global meaning while the search results have
// focus: the quit key and the playback keys. The plain arrows scope the search there instead of
// seeking, so only their shifted forms seek.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key passes to the global keys.
func passesSearch(key string) bool {
	switch key {
	case "q", "space", "n", "p", "s", "r", "+", "=", "-", "m", "shift+left", "shift+right":
		return true
	default:
		return false
	}
}

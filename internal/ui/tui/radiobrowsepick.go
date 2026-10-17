// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// choices returns the entries of a picker's menu: any and the choices of a filter, with a row
// that says the list is loading or failed while it has not loaded, or the sorts.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []browseChoice: the entries.
func (s *browseState) choices(kind pickKind) []browseChoice {
	switch kind {
	case pickSort:
		sorts := make([]browseChoice, 0, int(browseByName))
		for _, each := range []browseSort{browsePopular, browseClicked, browseByName} {
			sorts = append(sorts, browseChoice{name: each.name(), value: each.name(), count: 0, note: false})
		}

		return sorts
	case pickCodec:
		choices := []browseChoice{anyChoice()}
		for _, codec := range []string{"MP3", "AAC", "AAC+", "OGG", "FLAC"} {
			choices = append(choices, browseChoice{name: codec, value: codec, count: 0, note: false})
		}

		return choices
	case pickTag, pickCountry, pickLanguage:
		return s.listChoices(kind)
	default:
		return nil
	}
}

// listChoices returns the entries of a tag, country or language picker's menu: any and the
// list's choices, or a row that says the list is loading or failed while it has not loaded.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []browseChoice: the entries.
func (s *browseState) listChoices(kind pickKind) []browseChoice {
	choices := []browseChoice{anyChoice()}
	listed := s.lists[kind]

	switch {
	case listed == nil || listed.loading:
		return append(choices, browseChoice{name: listLoadingCopy, value: "", count: 0, note: true})
	case listed.err != nil:
		return append(choices, browseChoice{name: listFailedCopy, value: "", count: 0, note: true})
	default:
		return append(choices, listed.choices...)
	}
}

// openPicker opens a picker's menu with the cursor on the choice in use, and asks for its list
// when it has not loaded, or failed to.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request for the list, which delivers a browseListMsg, or nil.
func (s *browseState) openPicker(kind pickKind) tea.Cmd {
	s.typing = false
	s.picker = browsePicker{kind: kind, cursor: 0, open: true}

	cmd := s.loadList(kind)
	current := s.filters.value(kind)

	at := slices.IndexFunc(s.choices(kind), func(choice browseChoice) bool { return choice.shows(current) })

	s.picker.cursor = max(at, 0)

	return cmd
}

// pickKey handles a key press while a picker's menu is open. The movement keys move the cursor,
// left and right open the picker beside it, enter takes the choice under the cursor, and esc
// closes the menu, as the key that opened it does. The quit keys still quit, and every other key
// does nothing until the menu closes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the query a new choice starts, the request for a list, tea.Quit, or nil.
func (s *browseState) pickKey(key string) tea.Cmd {
	switch key {
	case "q", keymap.Quit:
		return tea.Quit
	case keymap.Left:
		return s.openPicker(s.picker.kind.step(-1))
	case keymap.Right:
		return s.openPicker(s.picker.kind.step(1))
	case keymap.Enter:
		return s.choose()
	case keymap.Esc, keymap.Find, keymap.SortMenu:
		s.picker.open = false
	default:
		if paging.Moves(key) {
			s.picker.cursor = paging.Moved(s.picker.cursor, len(s.choices(s.picker.kind)), pickPage, key)
		}
	}

	return nil
}

// choose takes the choice under the picker's cursor and closes its menu. A new choice starts a
// new query. The row that says the list is loading or failed takes nothing.
//
// Returns:
//   - tea.Cmd: the query, or nil when the choice changed nothing.
func (s *browseState) choose() tea.Cmd {
	kind, choices := s.picker.kind, s.choices(s.picker.kind)
	if s.picker.cursor >= len(choices) || choices[s.picker.cursor].note {
		return nil
	}

	picked := choices[s.picker.cursor]
	before := s.filters

	s.picker.open = false

	switch kind {
	case pickTag:
		s.filters.tag = picked.value
	case pickCountry:
		s.filters.country = picked.value
	case pickLanguage:
		s.filters.language = picked.value
	case pickCodec:
		s.filters.codec = picked.value
	case pickSort:
		s.filters.sort = browseSort(s.picker.cursor + 1)
	default:
		return nil
	}

	if s.filters == before {
		return nil
	}

	return s.restart()
}

// loadList asks for the tag, country or language list a picker offers, unless it has loaded or
// is on its way.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request, which delivers a browseListMsg, or nil.
func (s *browseState) loadList(kind pickKind) tea.Cmd {
	var fetch func(ctx context.Context) ([]browser.Count, error)

	dir := s.finder.dir

	switch kind {
	case pickTag:
		fetch = dir.Tags
	case pickCountry:
		fetch = dir.Countries
	case pickLanguage:
		fetch = dir.Languages
	case pickCodec, pickSort:
		return nil
	default:
		return nil
	}

	if listed := s.lists[kind]; listed != nil && (listed.loading || listed.err == nil) {
		return nil
	}

	s.lists[kind] = &browseList{err: nil, choices: nil, loading: true}

	return s.run(func(ctx context.Context) tea.Msg {
		counts, err := fetch(ctx)

		return browseListMsg{err: err, counts: counts, kind: kind}
	})
}

// landList takes in a list a picker offers. A country without a code is left out, since the
// filter takes the code.
//
// Parameters:
//   - msg: the list or its failure.
func (s *browseState) landList(msg *browseListMsg) {
	listed := &browseList{err: msg.err, choices: nil, loading: false}

	s.lists[msg.kind] = listed

	if msg.err != nil {
		return
	}

	listed.choices = make([]browseChoice, 0, len(msg.counts))

	for _, entry := range msg.counts {
		value := entry.Name
		if msg.kind == pickCountry {
			value = entry.Code
		}

		if value != "" {
			listed.choices = append(listed.choices, browseChoice{
				name: entry.Name, value: value, count: entry.Stations, note: false,
			})
		}
	}
}

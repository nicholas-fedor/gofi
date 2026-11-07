// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Pick takes the entry of the open picker's menu at a place, such as for a click on the entry.
// It acts as enter does with the cursor on the entry.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - tea.Cmd: the query a new choice starts, or nil.
func (s *Browser) Pick(index int) tea.Cmd {
	s.picker.cursor = index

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
	switch key {
	case keymap.Close, keymap.Quit:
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

// choices returns the entries of a picker's menu. A filter's menu holds any and the filter's
// choices, with a row that says the list is loading or failed while it has not loaded. The
// sort's menu holds the sorts.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []choice: the entries.
func (s *Browser) choices(kind Picker) []choice {
	switch kind {
	case PickSort:
		sorts := make([]choice, 0, int(sortByName))
		for _, each := range []sortOrder{sortPopular, sortClicked, sortByName} {
			sorts = append(sorts, choice{name: each.name(), value: each.name(), count: 0, note: false})
		}

		return sorts
	case PickCodec:
		codecs := []choice{anyChoice()}
		for _, codec := range []string{"MP3", "AAC", "AAC+", "OGG", "FLAC"} {
			codecs = append(codecs, choice{name: codec, value: codec, count: 0, note: false})
		}

		return codecs
	case PickTag, PickCountry, PickLanguage:
		return s.listChoices(kind)
	default:
		return nil
	}
}

// choose takes the choice under the picker's cursor and closes its menu. A new choice starts a
// new query. The row that says the list is loading or failed takes nothing.
//
// Returns:
//   - tea.Cmd: the query, or nil when the choice changed nothing.
func (s *Browser) choose() tea.Cmd {
	kind, entries := s.picker.kind, s.choices(s.picker.kind)
	if s.picker.cursor >= len(entries) || entries[s.picker.cursor].note {
		return nil
	}

	picked := entries[s.picker.cursor]
	before := s.filters

	s.picker.open = false

	switch kind {
	case PickTag:
		s.filters.tag = picked.value
	case PickCountry:
		s.filters.country = picked.value
	case PickLanguage:
		s.filters.language = picked.value
	case PickCodec:
		s.filters.codec = picked.value
	case PickSort:
		s.filters.sort = sortOrder(s.picker.cursor + 1)
	default:
		return nil
	}

	if s.filters == before {
		return nil
	}

	return s.restart()
}

// landList takes in a list a picker offers. A country without a code is left out, since the
// filter takes the code.
//
// Parameters:
//   - msg: the list or its failure.
func (s *Browser) landList(msg *listMsg) {
	listed := &choiceList{err: msg.err, choices: nil, loading: false}

	s.lists[msg.kind] = listed

	if msg.err != nil {
		return
	}

	listed.choices = make([]choice, 0, len(msg.counts))

	for _, entry := range msg.counts {
		value := entry.Name
		if msg.kind == PickCountry {
			value = entry.Code
		}

		if value != "" {
			listed.choices = append(listed.choices, choice{
				name: entry.Name, value: value, count: entry.Stations, note: false,
			})
		}
	}
}

// listChoices returns the entries of a tag, country or language picker's menu: any and the
// list's choices, or a row that says the list is loading or failed while it has not loaded.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []choice: the entries.
func (s *Browser) listChoices(kind Picker) []choice {
	entries := []choice{anyChoice()}
	listed := s.lists[kind]

	switch {
	case listed == nil || listed.loading:
		return append(entries, choice{name: listLoadingCopy, value: "", count: 0, note: true})
	case listed.err != nil:
		return append(entries, choice{name: listFailedCopy, value: "", count: 0, note: true})
	default:
		return append(entries, listed.choices...)
	}
}

// loadList asks for the tag, country or language list a picker offers, unless it has loaded or
// is on its way.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request, which delivers a listMsg, or nil.
func (s *Browser) loadList(kind Picker) tea.Cmd {
	var fetch func(ctx context.Context) ([]directory.Count, error)

	dir := s.dir

	switch kind {
	case PickTag:
		fetch = dir.Tags
	case PickCountry:
		fetch = dir.Countries
	case PickLanguage:
		fetch = dir.Languages
	case PickCodec, PickSort:
		return nil
	default:
		return nil
	}

	if listed := s.lists[kind]; listed != nil && (listed.loading || listed.err == nil) {
		return nil
	}

	s.lists[kind] = &choiceList{err: nil, choices: nil, loading: true}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		counts, err := fetch(ctx)

		return listMsg{err: err, counts: counts, kind: kind}
	})
}

// openPicker opens a picker's menu with the cursor on the choice in use, and asks for its list
// when it has not loaded, or failed to.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request for the list, which delivers a listMsg, or nil.
func (s *Browser) openPicker(kind Picker) tea.Cmd {
	s.typing = false
	s.picker = pickerMenu{kind: kind, cursor: 0, open: true}

	cmd := s.loadList(kind)
	current := s.filters.value(kind)

	at := slices.IndexFunc(s.choices(kind), func(entry choice) bool { return entry.shows(current) })

	s.picker.cursor = max(at, 0)

	return cmd
}

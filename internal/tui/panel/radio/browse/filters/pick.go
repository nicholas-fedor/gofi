// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package filters

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Lister lists the tags, countries and languages of the stations in radio-browser.info, which the
// pickers offer.
//
// Its calls run outside the update loop.
type Lister interface {
	// Tags returns the tags with the most working stations.
	Tags(ctx context.Context) ([]directory.Count, error)
	// Countries returns the countries with working stations.
	Countries(ctx context.Context) ([]directory.Count, error)
	// Languages returns the languages working stations speak.
	Languages(ctx context.Context) ([]directory.Count, error)
}

// State is what Browse's filter row and its menu hold: the filters, the lists the pickers offer
// and the picker whose menu is open.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as a [ListMsg] for [State.Land].
type State struct {
	// dir lists the tags, countries and languages.
	dir Lister
	// lists holds the tag, country and language lists the pickers offer, by picker.
	lists map[Picker]*choiceList
	// run turns a list's request into a command that runs outside the update loop.
	run ask.Run
	// filters are the tag, country, language, codec and sort the query asks for.
	filters Filters
	// picker is the picker whose menu is open, if any.
	picker PickerMenu
}

// ListMsg delivers the tag, country or language list a picker offers, or why it could not be
// loaded.
type ListMsg struct {
	// err is the failure, or nil.
	err error
	// counts are the entries, as the directory lists them.
	counts []directory.Count
	// kind is the picker.
	kind Picker
}

// OfflineCopy follows style.GlyphFailed when the directory does not answer.
const OfflineCopy = "radio-browser.info offline"

// New returns the filter row in its first state.
//
// That state has:
//   - no filter.
//   - the most popular stations first.
//   - no list loaded.
//   - no menu open.
//
// Parameters:
//   - dir: what lists the tags, countries and languages.
//   - run: how the requests for the lists run.
//
// Returns:
//   - *State: the filter row.
func New(dir Lister, run ask.Run) *State {
	return &State{
		dir: dir, run: run, lists: make(map[Picker]*choiceList),
		filters: Filters{tag: "", country: "", language: "", codec: "", sort: sortPopular},
		picker:  PickerMenu{Kind: PickTag, Cursor: 0, Open: false},
	}
}

// Choices returns the entries of a picker's menu.
//
// A filter's menu holds any and the filter's choices, with a row that says the list is loading or
// failed while it has not loaded. The sort's menu holds the sorts.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []Choice: the entries.
func (s *State) Choices(kind Picker) []Choice {
	switch kind {
	case PickSort:
		sorts := make([]Choice, 0, int(sortByName))
		for _, each := range []sortOrder{sortPopular, sortClicked, sortByName} {
			sorts = append(sorts, Choice{Name: each.name(), Value: each.name(), Count: 0, Note: false})
		}

		return sorts
	case PickCodec:
		codecs := []Choice{anyChoice()}
		for _, codec := range []string{"MP3", "AAC", "AAC+", "OGG", "FLAC"} {
			codecs = append(codecs, Choice{Name: codec, Value: codec, Count: 0, Note: false})
		}

		return codecs
	case PickTag, PickCountry, PickLanguage:
		return s.listChoices(kind)
	default:
		return nil
	}
}

// Choose takes the choice under the picker's cursor and closes its menu.
//
// The row that says the list is loading or failed takes nothing and leaves the menu open.
//
// Returns:
//   - bool: whether the choice changed the filters, which starts a new query.
func (s *State) Choose() bool {
	kind, entries := s.picker.Kind, s.Choices(s.picker.Kind)
	if s.picker.Cursor >= len(entries) || entries[s.picker.Cursor].Note {
		return false
	}

	picked := entries[s.picker.Cursor]
	before := s.filters

	s.picker.Open = false

	switch kind {
	case PickTag:
		s.filters.tag = picked.Value
	case PickCountry:
		s.filters.country = picked.Value
	case PickLanguage:
		s.filters.language = picked.Value
	case PickCodec:
		s.filters.codec = picked.Value
	case PickSort:
		s.filters.sort = sortOrder(s.picker.Cursor + 1)
	default:
		return false
	}

	return s.filters != before
}

// Close closes the open picker's menu, if any.
func (s *State) Close() {
	s.picker.Open = false
}

// Filters returns the filters and the sort a query asks for.
//
// Returns:
//   - Filters: the filters.
func (s *State) Filters() Filters {
	return s.filters
}

// Land takes in a list a picker offers.
//
// A country without a code is left out, since the filter takes the code.
//
// Parameters:
//   - msg: the list or its failure.
func (s *State) Land(msg *ListMsg) {
	listed := &choiceList{err: msg.err, choices: nil, loading: false}

	s.lists[msg.kind] = listed

	if msg.err != nil {
		return
	}

	listed.choices = make([]Choice, 0, len(msg.counts))

	for _, entry := range msg.counts {
		value := entry.Name
		if msg.kind == PickCountry {
			value = entry.Code
		}

		if value != "" {
			listed.choices = append(listed.choices, Choice{
				Name: entry.Name, Value: value, Count: entry.Stations, Note: false,
			})
		}
	}
}

// Menu returns the picker whose menu is open or last opened, and the cursor in its menu.
//
// Returns:
//   - PickerMenu: the picker and its cursor.
func (s *State) Menu() PickerMenu {
	return s.picker
}

// Move moves the cursor of the open picker's menu for a list key.
//
// Page up and page down move it 10 entries.
//
// Parameters:
//   - key: the list key.
func (s *State) Move(key string) {
	s.picker.Cursor = paging.Moved(s.picker.Cursor, len(s.Choices(s.picker.Kind)), pickPage, key)
}

// Open opens a picker's menu with the cursor on the choice in use, and asks for its list when it
// has not loaded, or failed to.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request for the list, which delivers a [ListMsg], or nil.
func (s *State) Open(kind Picker) tea.Cmd {
	s.picker = PickerMenu{Kind: kind, Cursor: 0, Open: true}

	cmd := s.load(kind)
	current := s.filters.Value(kind)

	at := slices.IndexFunc(s.Choices(kind), func(entry Choice) bool { return entry.shows(current) })

	s.picker.Cursor = max(at, 0)

	return cmd
}

// Point puts the cursor of the open picker's menu on an entry.
//
// Parameters:
//   - index: the entry's place in the menu.
func (s *State) Point(index int) {
	s.picker.Cursor = index
}

// listChoices returns the entries of a tag, country or language picker's menu: any and the
// list's choices, or a row that says the list is loading or failed while it has not loaded.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - []Choice: the entries.
func (s *State) listChoices(kind Picker) []Choice {
	entries := []Choice{anyChoice()}
	listed := s.lists[kind]

	switch {
	case listed == nil || listed.loading:
		return append(entries, Choice{Name: listLoadingCopy, Value: "", Count: 0, Note: true})
	case listed.err != nil:
		return append(entries, Choice{Name: listFailedCopy, Value: "", Count: 0, Note: true})
	default:
		return append(entries, listed.choices...)
	}
}

// load asks for the tag, country or language list a picker offers, unless it has loaded or is on
// its way.
//
// Parameters:
//   - kind: the picker.
//
// Returns:
//   - tea.Cmd: the request, which delivers a [ListMsg], or nil.
func (s *State) load(kind Picker) tea.Cmd {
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

	return s.run(func(ctx context.Context) tea.Msg {
		counts, err := fetch(ctx)

		return ListMsg{err: err, counts: counts, kind: kind}
	})
}

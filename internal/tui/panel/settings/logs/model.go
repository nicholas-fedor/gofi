// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// State is the Log section.
//
// It holds no lock, so only the update loop may use it.
type State struct {
	// reader reads the entries, or is nil when gofi keeps none.
	reader logging.Reader
	// shown are the entries that match the filter, newest first.
	shown []logging.Entry
	// all are the entries read last, newest first.
	all []logging.Entry
	// list is the cursor and scroll position of the entries.
	list paging.Position
	// written is how many entries the log had written at the last read.
	written int
	// rows is how many entries fit in the list.
	rows int
	// filter is the lowest level the list shows.
	filter Filter
}

// Filter is which entries the section lists.
type Filter int

// The filters, in the order their pills show.
const (
	// FilterErrors lists the errors.
	FilterErrors Filter = iota
	// FilterWarnings lists the warnings and the errors.
	FilterWarnings
	// FilterAll lists every entry gofi keeps.
	FilterAll
	// filters is how many filters there are.
	filters
)

// New returns the Log section with every entry in the list.
//
// Parameters:
//   - reader: reads the entries, or is nil when gofi keeps none.
//
// Returns:
//   - *State: the section, which reads the entries when it shows.
func New(reader logging.Reader) *State {
	return &State{
		reader: reader, shown: nil, all: nil, list: paging.Position{Cursor: 0, Offset: 0, Free: false},
		written: 0, rows: 0, filter: FilterAll,
	}
}

// Read reads the entries again when new ones were logged, and keeps the cursor on the entry it
// was on.
func (s *State) Read() {
	if s.reader == nil {
		return
	}

	entries, written := s.reader.Entries()
	if written == s.written && s.all != nil {
		return
	}

	slices.Reverse(entries)

	added := written - s.written
	if s.all == nil {
		added = 0
	}

	s.all, s.written = entries, written
	s.apply(added)
}

// Resize fits the list to the main panel, below the section's title and above the details.
//
// Parameters:
//   - area: the main panel, border included.
func (s *State) Resize(area layout.Rect) {
	s.rows = max(area.Height-style.BorderCells-1-listTop-detailRows, 1)
	s.list.Fit(s.rows, len(s.shown))
}

// SetFilter lists the entries that match a filter, with the cursor on the newest.
//
// Parameters:
//   - filter: the filter.
func (s *State) SetFilter(filter Filter) {
	if filter < FilterErrors || filter >= filters {
		return
	}

	s.filter = filter
	s.list = paging.Position{Cursor: 0, Offset: 0, Free: false}
	s.apply(0)
}

// ShowFailure reads the entries and puts the cursor on the newest entry of a failure, as the log
// key and a click on a failure's toast do. A filter that hides the entry gives way to All. For a
// failure with no entry, the cursor goes to the newest entry.
//
// Parameters:
//   - failure: the failure's text, as the log has it, or "" for the newest entry.
func (s *State) ShowFailure(failure string) {
	s.Read()

	at := slices.IndexFunc(s.all, func(entry logging.Entry) bool {
		return failure != "" && entry.Error == failure
	})
	if at >= 0 && s.all[at].Level < s.filter.lowest() {
		s.filter = FilterAll
	}

	s.SetFilter(s.filter)

	if at < 0 {
		return
	}

	s.list.Cursor = slices.IndexFunc(s.shown, func(entry logging.Entry) bool { return entry.Error == failure })
	s.list.Show(s.rows, len(s.shown))
}

// Shows reports whether any entry matches the filter.
//
// Returns:
//   - bool: whether it does.
func (s *State) Shows() bool {
	return len(s.shown) > 0
}

// apply lists the entries that match the filter. Entries logged since the last read go on top,
// and the cursor moves down with its entry, unless it is on the newest.
//
// Parameters:
//   - added: how many entries were logged since the last read.
func (s *State) apply(added int) {
	lowest := s.filter.lowest()

	s.shown = slices.DeleteFunc(slices.Clone(s.all), func(entry logging.Entry) bool {
		return entry.Level < lowest
	})

	if s.list.Cursor > 0 {
		for i := range min(added, len(s.all)) {
			if s.all[i].Level >= lowest {
				s.list.Cursor++
			}
		}
	}

	s.list.Fit(s.rows, len(s.shown))
}

// lowest returns the lowest level that matches a filter.
//
// Returns:
//   - zerolog.Level: the level.
func (f Filter) lowest() zerolog.Level {
	switch f {
	case FilterErrors:
		return zerolog.ErrorLevel
	case FilterWarnings:
		return zerolog.WarnLevel
	case FilterAll, filters:
		return zerolog.InfoLevel
	default:
		return zerolog.InfoLevel
	}
}

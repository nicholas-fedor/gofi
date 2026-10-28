// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Directory finds stations in radio-browser.info. Its calls run outside the update loop.
type Directory interface {
	// Search returns the working stations that match query.
	Search(ctx context.Context, query *directory.Query) ([]directory.Station, error)
	// Tags returns the tags with the most working stations.
	Tags(ctx context.Context) ([]directory.Count, error)
	// Countries returns the countries with working stations.
	Countries(ctx context.Context) ([]directory.Count, error)
	// Languages returns the languages working stations speak.
	Languages(ctx context.Context) ([]directory.Count, error)
}

// Noter remembers the radio-browser.info ID of a station played straight from Browse, so its
// start tells the directory, as the start of a station added from there does.
type Noter interface {
	// Note remembers the ID of the station a stream URL plays.
	Note(rawURL, id string)
}

// Adder adds the stations Browse finds to the stations the user keeps.
type Adder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
}

// Controls is the part of the playback controller Browse drives.
type Controls interface {
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []playback.Item, start int) error
}

// Deps is what Browse finds stations in and drives outside itself.
type Deps struct {
	// Directory is radio-browser.info.
	Directory Directory
	// Noter remembers the stations played from Browse, or is nil.
	Noter Noter
	// Adder adds the stations Browse finds, or is nil.
	Adder Adder
	// Ctrl plays the stations.
	Ctrl Controls
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Call turns a controller call into a command that runs outside the update loop and reports
	// its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
}

// State is the state of Browse: the search, the filters, the stations found, the cursor, the open
// picker, and whether Browse shows.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as messages for Update.
type State struct {
	// root is the context every request of Browse derives from.
	root context.Context //nolint:containedctx // Each query's requests end when the next query starts.
	// ctx bounds the requests of the current query, or is nil before the first query.
	ctx context.Context //nolint:containedctx // The next query cancels the requests of this one.
	// deps is the directory and what plays, counts and adds what it finds.
	deps Deps
	// cancel ends the requests of the current query, or is nil before the first query.
	cancel context.CancelFunc
	// lists holds the tag, country and language lists the pickers offer, by picker.
	lists map[Picker]*choiceList
	// results holds the stations of the query that have loaded.
	results *paging.Window[directory.Station]
	// asked is the search text the results are for.
	asked string
	// filters are the tag, country, language, codec and sort the query asks for.
	filters filters
	// query is the search text as typed.
	query form.Input
	// picker is the picker whose menu is open, if any.
	picker pickerMenu
	// pos is the cursor and the first visible row.
	pos paging.Position
	// rows is how many stations fit below the table header, or 0 when not known yet.
	rows int
	// gen numbers the queries, so the answers to an older one are dropped.
	gen uint64
	// typed numbers the edits of the search text, so only the pause after the last one starts a
	// query.
	typed uint64
	// typing reports whether the search field has focus and takes the keys.
	typing bool
	// shown reports whether Browse shows in the Radio panel's place.
	shown bool
}

// New returns Browse closed, with no search text, no filter, the most popular stations first and
// nothing loaded.
//
// Parameters:
//   - ctx: the context every request of Browse derives from.
//   - deps: the directory, what notes the plays and adds the stations, the controller that plays
//     them, and how its work and calls run.
//
// Returns:
//   - *State: the state, which asks nothing until it opens.
func New(ctx context.Context, deps Deps) *State {
	return &State{
		root: ctx, deps: deps, ctx: nil, cancel: nil, lists: make(map[Picker]*choiceList),
		results: paging.NewWindow[directory.Station](paging.DefaultPageSize), asked: "", query: form.NewInput(""),
		filters: filters{tag: "", country: "", language: "", codec: "", sort: sortPopular},
		picker:  pickerMenu{kind: PickTag, cursor: 0, open: false}, pos: paging.Position{Cursor: 0, Offset: 0},
		rows: 0, gen: 0, typed: 0, typing: false, shown: false,
	}
}

// Close goes back to the Radio list, closing the open picker's menu and the search field.
func (s *State) Close() {
	s.shown, s.picker.open, s.typing = false, false, false
}

// ClosePicker closes the open picker's menu, if any. A nil Browse has none.
func (s *State) ClosePicker() {
	if s.Picking() {
		s.picker.open = false
	}
}

// Open shows Browse in the Radio list's place. Its first query starts the first time it opens,
// and it keeps its search and its stations when it opens again.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list shows, or nil.
func (s *State) Open() tea.Cmd {
	s.shown = true

	return tea.Batch(s.fit(s.rows), s.start())
}

// Resize takes how many rows the inside of the Radio panel holds, which Browse shows its search
// field, its filters and as many stations as fit below them in.
//
// Parameters:
//   - rows: the rows inside the panel's border.
//
// Returns:
//   - tea.Cmd: the commands for the stations the taller list may now show, or nil.
func (s *State) Resize(rows int) tea.Cmd {
	return s.fit(rows - head)
}

// fetch asks for the pages of the stations around the cursor that are neither loaded nor in
// flight, under the current query's context.
//
// Returns:
//   - tea.Cmd: one command per page, each delivering a pageMsg, or nil when none is missing.
func (s *State) fetch() tea.Cmd {
	if s.cancel == nil {
		return nil
	}

	pages := s.results.Missing(s.pos.Cursor, s.rows)
	if len(pages) == 0 {
		return nil
	}

	ctx, dir, gen, size := s.ctx, s.deps.Directory, s.gen, s.results.Size()
	cmds := make([]tea.Cmd, 0, len(pages))

	for _, index := range pages {
		query := s.filters.query(s.asked, index, size)

		cmds = append(cmds, func() tea.Msg {
			found, err := dir.Search(ctx, &query)

			return pageMsg{err: err, found: found, gen: gen, index: index}
		})
	}

	return tea.Batch(cmds...)
}

// fit takes how many stations fit below the table header.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - tea.Cmd: the commands for the pages the taller list may now show, or nil.
func (s *State) fit(rows int) tea.Cmd {
	length, _ := s.results.Length()

	s.rows = max(rows, 0)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, length)

	return s.fetch()
}

// halt ends the requests in flight.
func (s *State) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}
}

// move moves the cursor for a list key, keeps it in view, and asks for the stations it reaches.
//
// Parameters:
//   - key: the list key.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) move(key string) tea.Cmd {
	length, _ := s.results.Length()

	s.pos.Cursor = paging.Moved(s.pos.Cursor, length, s.rows, key)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, length)

	return s.fetch()
}

// point puts the cursor on a station a click picked.
//
// Parameters:
//   - index: the station's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) point(index int) tea.Cmd {
	length, _ := s.results.Length()

	s.pos.Point(min(index, max(length-1, 0)), s.rows, length)

	return s.fetch()
}

// restart starts a new query for the search text and the filters: it ends the requests of the
// last one, empties the list and asks for its first stations.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *State) restart() tea.Cmd {
	s.halt()

	s.gen++

	s.asked = s.query.Text()

	s.results.Reset()

	s.pos = paging.Position{Cursor: 0, Offset: 0}
	//nolint:fatcontext // Each query derives from the root context, never from the last query's.
	s.ctx, s.cancel = context.WithCancel(s.root)

	return s.fetch()
}

// start asks for the first stations, unless a query has started already, as when Browse opens
// again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil.
func (s *State) start() tea.Cmd {
	if s.cancel != nil {
		return nil
	}

	return s.restart()
}

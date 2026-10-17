// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// StationDirectory finds stations in radio-browser.info for the Radio view's Browse. Its calls
// run outside the update loop.
type StationDirectory interface {
	// Search returns the working stations that match query.
	Search(ctx context.Context, query *browser.Query) ([]browser.Station, error)
	// Tags returns the tags with the most working stations.
	Tags(ctx context.Context) ([]browser.Count, error)
	// Countries returns the countries with working stations.
	Countries(ctx context.Context) ([]browser.Count, error)
	// Languages returns the languages working stations speak.
	Languages(ctx context.Context) ([]browser.Count, error)
}

// ClickNoter remembers the radio-browser.info ID of a station played straight from Browse, so
// its start tells the directory, as the start of a station added from there does.
type ClickNoter interface {
	// Note remembers the ID of the station a stream URL plays.
	Note(rawURL, id string)
}

// RadioOptions configures the Radio view's dialogs and Browse for [NewModel].
type RadioOptions struct {
	// Stations adds, changes, removes and imports the stations the Radio view lists. Without it,
	// the Radio view opens none of its dialogs.
	Stations StationEditor
	// Directory is radio-browser.info, which Browse asks once it opens. Without it, the Radio
	// view offers no Browse.
	Directory StationDirectory
	// Picks remembers the stations played from Browse, so their starts tell the directory, or is
	// nil.
	Picks ClickNoter
}

// radioFinder is what the Radio view's Browse works with: the directory, what counts its plays,
// what adds the stations it finds, and the context its requests derive from.
type radioFinder struct {
	// root is the context every request of Browse derives from.
	root context.Context //nolint:containedctx // Each query's requests end when the next query starts.
	// dir is radio-browser.info, or nil for a model that offers no Browse.
	dir StationDirectory
	// noter remembers the stations played from Browse, or nil.
	noter ClickNoter
	// adder adds the stations Browse finds, or nil.
	adder stationAdder
}

// browseState is the state of the Radio view's Browse: the search, the filters, the stations
// found, the cursor and the open picker.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as messages for update.
type browseState struct {
	// finder is the directory and what plays, counts and adds what it finds.
	finder radioFinder
	// player plays the stations.
	player queuer
	// ctx bounds the requests of the current query, or is nil before the first query.
	ctx context.Context //nolint:containedctx // The next query cancels the requests of this one.
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// cancel ends the requests of the current query, or is nil before the first query.
	cancel context.CancelFunc
	// lists holds the tag, country and language lists the pickers offer, by picker.
	lists map[pickKind]*browseList
	// results holds the stations of the query that have loaded.
	results *paging.Window[browser.Station]
	// asked is the search text the results are for.
	asked string
	// filters are the tag, country, language, codec and sort the query asks for.
	filters browseFilters
	// query is the search text as typed.
	query form.Input
	// picker is the picker whose menu is open, if any.
	picker browsePicker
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
}

// browsePageMsg delivers one page of the stations of a query, or why it could not be loaded.
type browsePageMsg struct {
	// err is the failure, or nil.
	err error
	// found are the page's stations.
	found []browser.Station
	// gen is the query's number.
	gen uint64
	// index is the page's place in the listing.
	index int
}

// browseTickMsg starts the query of the search text once typing has paused.
type browseTickMsg struct {
	// typed is the number of the edit the pause follows.
	typed uint64
}

// browseAddedMsg delivers the outcome of adding a station Browse found to the stations.
type browseAddedMsg struct {
	// err is the failure, or nil.
	err error
	// name is the station's name.
	name string
}

// browseDebounce is how long typing must pause before the search starts.
const browseDebounce = 300 * time.Millisecond

// The radio-browser.info client finds the stations, and the picks count their plays.
var (
	_ StationDirectory = (*browser.Client)(nil)
	_ ClickNoter       = (*stations.Picks)(nil)
)

// newBrowseState returns Browse with no search text, no filter, the most popular stations first
// and nothing loaded.
//
// Parameters:
//   - finder: the directory and what plays, counts and adds what it finds.
//   - player: plays the stations.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *browseState: the state, which asks nothing until start is called.
func newBrowseState(finder *radioFinder, player queuer, run runFunc) *browseState {
	return &browseState{
		finder: *finder, player: player, run: run, ctx: nil, cancel: nil, lists: make(map[pickKind]*browseList),
		results: paging.NewWindow[browser.Station](paging.DefaultPageSize), asked: "", query: form.NewInput(""),
		filters: browseFilters{tag: "", country: "", language: "", codec: "", sort: browsePopular},
		picker:  browsePicker{kind: pickTag, cursor: 0, open: false}, pos: paging.Position{Cursor: 0, Offset: 0},
		rows: 0, gen: 0, typed: 0, typing: false,
	}
}

// fetch asks for the pages of the stations around the cursor that are neither loaded nor in
// flight, under the current query's context.
//
// Returns:
//   - tea.Cmd: one command per page, each delivering a browsePageMsg, or nil when none is missing.
func (s *browseState) fetch() tea.Cmd {
	if s.cancel == nil {
		return nil
	}

	pages := s.results.Missing(s.pos.Cursor, s.rows)
	if len(pages) == 0 {
		return nil
	}

	ctx, dir, gen, size := s.ctx, s.finder.dir, s.gen, s.results.Size()
	cmds := make([]tea.Cmd, 0, len(pages))

	for _, index := range pages {
		query := s.filters.query(s.asked, index, size)

		cmds = append(cmds, func() tea.Msg {
			found, err := dir.Search(ctx, &query)

			return browsePageMsg{err: err, found: found, gen: gen, index: index}
		})
	}

	return tea.Batch(cmds...)
}

// halt ends the requests in flight.
func (s *browseState) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}
}

// land takes in one page of stations. A page of an older query is dropped.
//
// Parameters:
//   - msg: the page or its failure.
//
// Returns:
//   - tea.Cmd: the commands for the pages the cursor still needs, or nil.
func (s *browseState) land(msg *browsePageMsg) tea.Cmd {
	if msg.gen != s.gen {
		return nil
	}

	if msg.err != nil {
		s.results.Fail(msg.index, msg.err)

		return nil
	}

	s.results.Store(msg.index, sources.Page[browser.Station]{Items: msg.found, Total: sources.TotalUnknown})

	return s.fetch()
}

// move moves the cursor for a list key, keeps it in view, and asks for the stations it reaches.
//
// Parameters:
//   - key: the list key.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *browseState) move(key string) tea.Cmd {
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
func (s *browseState) point(index int) tea.Cmd {
	length, _ := s.results.Length()

	s.pos.Point(min(index, max(length-1, 0)), s.rows, length)

	return s.fetch()
}

// resize takes how many stations fit below the table header.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - tea.Cmd: the commands for the pages the taller list may now show, or nil.
func (s *browseState) resize(rows int) tea.Cmd {
	length, _ := s.results.Length()

	s.rows = max(rows, 0)
	s.pos.Offset = paging.Scrolled(s.pos.Offset, s.pos.Cursor, s.rows, length)

	return s.fetch()
}

// restart starts a new query for the search text and the filters: it ends the requests of the
// last one, empties the list and asks for its first stations.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *browseState) restart() tea.Cmd {
	s.halt()

	s.gen++

	s.asked = s.query.Text()

	s.results.Reset()

	s.pos = paging.Position{Cursor: 0, Offset: 0}
	//nolint:fatcontext // Each query derives from the root context, never from the last query's.
	s.ctx, s.cancel = context.WithCancel(s.finder.root)

	return s.fetch()
}

// start asks for the first stations, unless a query has started already, as when Browse opens
// again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil.
func (s *browseState) start() tea.Cmd {
	if s.cancel != nil {
		return nil
	}

	return s.restart()
}

// station returns the station under the cursor.
//
// Returns:
//   - browser.Station: the station.
//   - bool: whether a loaded station is under the cursor.
func (s *browseState) station() (browser.Station, bool) {
	return s.results.Row(s.pos.Cursor)
}

// update takes in the messages of Browse: the pages of its queries, the pauses in typing and
// the lists its pickers offer.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was Browse's.
func (s *browseState) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case browsePageMsg:
		return s.land(&msg), true
	case browseTickMsg:
		if msg.typed != s.typed || s.query.Text() == s.asked {
			return nil, true
		}

		return s.restart(), true
	case browseListMsg:
		s.landList(&msg)

		return nil, true
	default:
		return nil, false
	}
}

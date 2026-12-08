// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Directory finds stations in radio-browser.info. Its calls run outside the update loop.
type Directory interface {
	filters.Lister

	// Search returns the working stations that match query.
	Search(ctx context.Context, query *directory.Query) ([]directory.Station, error)
}

// Noter remembers the radio-browser.info ID of a station played straight from Browse. Its start
// is then counted in the directory, as the start of a station added from there is.
type Noter interface {
	// Note remembers the ID of the station a stream URL plays.
	Note(rawURL, id string)
}

// Adder adds the stations Browse finds to the stations the user keeps.
type Adder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
}

// Deps is what Browse finds and keeps stations with outside the view's runtime.
type Deps struct {
	// Directory is radio-browser.info, which Browse finds stations in, or nil to offer no Browse.
	Directory Directory
	// Noter remembers the stations played from Browse, or is nil.
	Noter Noter
	// Adder adds the stations Browse finds, or is nil.
	Adder Adder
}

// Streams says which stream addresses Browse marks on its rows: those of the stations the user
// marks as favorites, and those of the stations that would not play since gofi started.
type Streams struct {
	// Favorites holds the favorites' stream addresses.
	Favorites map[string]bool
	// Failed holds the stream addresses that would not play.
	Failed map[string]bool
}

// Browser is the state of Browse: the search, the filters, the stations found, the cursor, the open
// picker, and whether Browse shows.
//
// It holds no lock, so only the update loop may use it. Its requests run outside the loop and
// hand their answers back as messages for Update.
type Browser struct {
	// ctx bounds the requests of the current query, or is nil before the first query.
	ctx context.Context //nolint:containedctx // The next query cancels the requests of this one.
	// rt is what Browse plays its stations through and runs its requests with.
	rt *view.Runtime
	// dir is radio-browser.info.
	dir Directory
	// noter remembers the stations played from Browse, or is nil.
	noter Noter
	// adder adds the stations Browse finds, or is nil.
	adder Adder
	// cancel ends the requests of the current query, or is nil before the first query.
	cancel context.CancelFunc
	// filters has the query's filters and sort, and the picker whose menu is open.
	filters *filters.State
	// results lists the stations of the current query, under the query's number.
	results *list.List[directory.Station]
	// asked is the search text the results are for.
	asked string
	// query is the search text as typed.
	query form.Input
	// gen numbers the queries, which lets Browse drop the answers to an older one.
	gen uint64
	// typed numbers the edits of the search text, so only the pause after the last one starts a
	// query.
	typed uint64
	// typing reports whether the search field has focus and takes the keys.
	typing bool
	// shown reports whether Browse shows in the Radio panel's place.
	shown bool
}

// The radio-browser.info client finds the stations, and the picks count their plays.
var (
	_ Directory = (*directory.Client)(nil)
	_ Noter     = (*stations.Picks)(nil)
)

// New returns Browse closed, with an empty search and nothing loaded. Its filters match every
// station and its sort puts the most popular stations first. Without a directory there is no
// Browse.
//
// Parameters:
//   - rt: the player that plays the stations Browse finds, the context its requests derive from
//     and how its work and calls run.
//   - deps: the directory, with what notes and adds the stations it finds.
//
// Returns:
//   - *Browser: Browse, or nil without a directory.
func New(rt *view.Runtime, deps *Deps) *Browser {
	if deps.Directory == nil {
		return nil
	}

	return &Browser{
		rt: rt, dir: deps.Directory, noter: deps.Noter, adder: deps.Adder, ctx: nil, cancel: nil,
		filters: filters.New(deps.Directory, rt.Run),
		results: list.New(func(page list.PageMsg[directory.Station]) tea.Msg { return pageMsg{PageMsg: page} }),
		asked:   "", query: form.NewInput(""),
		gen: 0, typed: 0, typing: false, shown: false,
	}
}

// Close goes back to the Radio list, closing the open picker's menu and the search field.
func (s *Browser) Close() {
	s.shown, s.typing = false, false

	s.filters.Close()
}

// ClosePicker closes the open picker's menu, if any. A nil Browse has none.
func (s *Browser) ClosePicker() {
	if s.Picking() {
		s.filters.Close()
	}
}

// Help returns the keys Browse takes in its own way, which the help overlay names after the global
// groups while Browse shows:
//   - / for the search field, f for the first filter and ctrl+o for the sort.
//   - a to add the station under the cursor to the user's own.
//   - ctrl+r to ask radio-browser.info again.
//
// Returns:
//   - keymap.Group: the BROWSE group.
func (s *Browser) Help() keymap.Group {
	return keymap.Group{Title: helpTitle, Entries: []keymap.Entry{
		{Caps: keymap.Search, Text: "search", Keys: []string{keymap.Search}},
		{Caps: keymap.Filter, Text: "filter", Keys: []string{keymap.Filter}},
		{Caps: keymap.SortMenu, Text: "sort", Keys: []string{keymap.SortMenu}},
		{Caps: keymap.Add, Text: "add station", Keys: []string{keymap.Add}},
		{Caps: keymap.Refresh, Text: "refresh", Keys: []string{keymap.Refresh}},
	}}
}

// Open shows Browse in the Radio list's place. Its first query starts the first time it opens,
// and it keeps its search and its stations when it opens again.
//
// Returns:
//   - tea.Cmd: the commands for the stations the list shows, or nil.
func (s *Browser) Open() tea.Cmd {
	s.shown = true

	return tea.Batch(s.fetch(), s.start())
}

// Resize takes how many rows the inside of the Radio panel has. Browse shows its search field,
// its filters and as many stations as fit below them in those rows.
//
// Parameters:
//   - rows: the rows inside the panel's border.
//
// Returns:
//   - tea.Cmd: the commands for the stations the taller list may now show, or nil.
func (s *Browser) Resize(rows int) tea.Cmd {
	s.results.Resize(rows - head)

	return s.fetch()
}

// fetch asks for the pages of the stations around the cursor that are neither loaded nor in
// flight, under the current query's context.
//
// Returns:
//   - tea.Cmd: one command per page, each delivering a pageMsg, or nil when none is missing or no
//     query has started.
func (s *Browser) fetch() tea.Cmd {
	return s.results.Load(s.ctx, s.gen)
}

// halt ends the requests in flight.
func (s *Browser) halt() {
	if s.cancel != nil {
		s.cancel()

		s.cancel = nil
	}
}

// move moves the cursor for a list key and keeps it in view. It asks for the missing stations
// around the cursor's new place.
//
// Parameters:
//   - key: the list key.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *Browser) move(key string) tea.Cmd {
	s.results.Move(key)

	return s.fetch()
}

// point puts the cursor on a station a click picked.
//
// Parameters:
//   - index: the station's place in the listing.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *Browser) point(index int) tea.Cmd {
	s.results.Point(index)

	return s.fetch()
}

// restart starts a new query for the search text and the filters. It ends the requests of the
// last one and empties the list. Then it asks for the new query's first stations.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func (s *Browser) restart() tea.Cmd {
	s.halt()

	s.gen++

	s.asked = s.query.Text()

	//nolint:fatcontext // Each query derives from the root context, never from the last query's.
	s.ctx, s.cancel = context.WithCancel(s.rt.Ctx)

	// The stations come from a public directory, so they load only around what shows.
	pages := catalog.Paging{Rows: 0, Local: false}
	s.results.Reset("", s.gen, stationPager(s.dir, s.asked, s.filters.Filters()), pages)

	return s.fetch()
}

// start asks for the first stations, unless a query has started already, as when Browse opens
// again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages, or nil.
func (s *Browser) start() tea.Cmd {
	if s.cancel != nil {
		return nil
	}

	return s.restart()
}

// stationPager returns what asks the directory for a page of the stations a query finds. The
// directory gives no total, so a page shorter than asked ends the listing.
//
// Parameters:
//   - dir: the directory.
//   - name: the search text, or "" for every name.
//   - asked: the filters and the sort of the query.
//
// Returns:
//   - list.Pager[directory.Station]: the pager.
func stationPager(dir Directory, name string, asked filters.Filters) list.Pager[directory.Station] {
	return func(ctx context.Context, offset, limit int) (catalog.Page[directory.Station], error) {
		query := asked.Query(name, offset, limit)

		found, err := dir.Search(ctx, &query)
		if err != nil {
			return catalog.Page[directory.Station]{}, fmt.Errorf("search stations: %w", err)
		}

		return catalog.Page[directory.Station]{Items: found, Total: catalog.TotalUnknown}, nil
	}
}

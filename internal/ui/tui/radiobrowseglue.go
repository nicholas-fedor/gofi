// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
)

// errNoAdder is returned for a station Browse found that the favorites cannot keep, because
// nothing adds it to the stations first.
var errNoAdder = errors.New("nothing adds stations")

// newBrowseView returns the Radio view's Browse of a model: it asks the model's directory, notes
// its plays with the model's picks, adds its stations through the model's station editor, and
// plays them through the model's controller. A model without a directory offers no Browse.
//
// Parameters:
//   - ctx: the context every request of Browse derives from.
//   - model: the model.
//
// Returns:
//   - *radiobrowse.State: Browse, closed, or nil without a directory.
func newBrowseView(ctx context.Context, model *Model) *radiobrowse.State {
	radioOpts := &model.opts.Radio
	if radioOpts.Directory == nil {
		return nil
	}

	deps := radiobrowse.Deps{
		Directory: radioOpts.Directory, Noter: nil, Adder: nil, Ctrl: model.ctrl, Run: model.run, Call: model.call,
	}

	if radioOpts.Picks != nil {
		deps.Noter = radioOpts.Picks
	}

	if radioOpts.Stations != nil {
		deps.Adder = radioOpts.Stations
	}

	return radiobrowse.New(ctx, deps)
}

// openBrowse shows Browse in place of the Radio list. A model without a directory offers no
// Browse.
//
// Returns:
//   - tea.Cmd: the commands for the first stations, or nil.
func (m *Model) openBrowse() tea.Cmd {
	if m.view.browse == nil {
		return nil
	}

	return m.view.browse.Open()
}

// browseKey handles a key press while Browse shows: esc goes back to the list, the favorite key
// marks or unmarks the station under the cursor, adding it to the stations first, and Browse
// takes its own keys. The main panel takes the focus as the search field does.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether Browse handled the key.
func (m *Model) browseKey(key string) (tea.Cmd, bool) {
	finder := m.view.browse

	switch key {
	case keymap.Esc:
		finder.Close()

		return nil, true
	case keymap.Favorite:
		return m.favoriteFound(), true
	default:
	}

	cmd, ok := finder.Key(key)

	m.focusBrowse()

	return cmd, ok
}

// focusBrowse gives the main panel the focus while Browse's search field has it.
func (m *Model) focusBrowse() {
	if m.view.browse.Typing() {
		m.view.focus = focusMain
	}
}

// landBrowseAdd takes in the outcome of adding a station Browse found: the station shows in the
// Radio view, and a toast names it. A station the stations hold already says so, and another
// failure is logged and toasted.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that list the stations and time the toast.
func (m *Model) landBrowseAdd(msg *radiobrowse.AddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.Err, stations.ErrExists):
		return m.view.toasts.Push(toast.Info, toastStationKnownTitle, msg.Name)
	case msg.Err != nil:
		m.log.Warn().Err(msg.Err).Msg("could not add the station")

		return m.view.toasts.Fail(msg.Err, toastStationAddTitle)
	default:
		return tea.Batch(m.view.radio.Load(), m.view.toasts.Push(toast.Info, toastStationAddedTitle, msg.Name))
	}
}

// favoriteFound marks the station under Browse's cursor as a favorite, or unmarks it when it is
// one. A station the stations do not hold, by its stream address, is added to them with what the
// directory lists of it and marked in one step. A station they hold keeps its place in them
// whichever way the press goes. A name another station has already says so, as a adds nothing
// for it.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg or, for a name another station
//     has, a [radiobrowse.AddedMsg], or nil while gofi keeps no favorites or no station is under
//     the cursor.
func (m *Model) favoriteFound() tea.Cmd {
	lib, db := m.opts.Favorites, m.opts.Store

	found, ok := m.view.browse.Station()
	if lib == nil || db == nil || !ok {
		return nil
	}

	entry, details := stations.Listed(&found)

	var adder stationAdder

	if m.opts.Radio.Stations != nil {
		adder = m.opts.Radio.Stations
	}

	return m.run(func(ctx context.Context) tea.Msg {
		station, err := keptStation(ctx, db, adder, &entry, details)
		fav := favorites.FromStation(&station)

		switch {
		case errors.Is(err, stations.ErrExists):
			return radiobrowse.AddedMsg{Err: err, Name: entry.Name}
		case err != nil:
			return favoriteToggledMsg{err: err, fav: fav, stream: "", added: false}
		default:
			return toggled(ctx, lib, &fav)
		}
	})
}

// keptStation returns the station the user added with a stream address, adding it first when
// the stations do not hold it.
//
// Parameters:
//   - ctx: bounds the lookups and the add.
//   - db: the database.
//   - adder: adds the station, or nil.
//   - entry: the station's name and stream address.
//   - details: what the directory lists of the station.
//
// Returns:
//   - stations.Station: the station.
//   - error: [stations.ErrExists] for a name another station has, errNoAdder when nothing adds
//     it, or the lookup or add failure.
func keptStation(
	ctx context.Context, db *store.Store, adder stationAdder, entry *stations.Entry, details stations.Details,
) (stations.Station, error) {
	station, err := stations.FindURL(ctx, db, entry.URL)

	switch {
	case err == nil:
		return station, nil
	case !errors.Is(err, stations.ErrNotAdded):
		return stations.Station{}, fmt.Errorf("find station: %w", err)
	case adder == nil:
		return stations.Station{}, errNoAdder
	default:
	}

	err = adder.AddStation(ctx, entry.Name, entry.URL, details)
	if err != nil {
		return stations.Station{}, fmt.Errorf("add station: %w", err)
	}

	station, err = stations.FindURL(ctx, db, entry.URL)
	if err != nil {
		return stations.Station{}, fmt.Errorf("find station: %w", err)
	}

	return station, nil
}

// browseClick hands a click to Browse when it hit one of Browse's zones, and gives the main panel
// the focus when the click put it in the search field.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is Browse's.
func (m *Model) browseClick(tag any) (tea.Cmd, bool) {
	if m.view.browse == nil {
		return nil, false
	}

	cmd, ok := m.view.browse.Click(tag)
	if ok {
		m.focusBrowse()
	}

	return cmd, ok
}

// browseDoubleClick hands a double-click to Browse when it hit one of its rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one Browse opens.
func (m *Model) browseDoubleClick(tag any) (tea.Cmd, bool) {
	if m.view.browse == nil {
		return nil, false
	}

	return m.view.browse.DoubleClick(tag)
}

// browseScroll hands a step of the wheel to Browse when it turned over one of its rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one Browse scrolls.
func (m *Model) browseScroll(tag any, key string) (tea.Cmd, bool) {
	if m.view.browse == nil {
		return nil, false
	}

	return m.view.browse.Scroll(tag, key)
}

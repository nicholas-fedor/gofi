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
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errNoAdder is returned for a station Browse found that the favorites cannot keep, because
// nothing adds it to the stations first.
var errNoAdder = errors.New("nothing adds stations")

// favoriteFound marks the station under Browse's cursor as a favorite, or unmarks it when it is
// one. A station the stations do not hold, by its stream address, is added to them with what the
// directory lists of it and marked in one step. A station they hold keeps its place in them
// whichever way the press goes. A name another station has already says so, as a adds nothing
// for it.
//
// Returns:
//   - tea.Cmd: the change, which delivers a favoriteToggledMsg or, for a name another station
//     has, a browseAddedMsg, or nil while gofi keeps no favorites or no station is under the
//     cursor.
func (m *Model) favoriteFound() tea.Cmd {
	lib, db, bs := m.opts.Favorites, m.opts.Store, m.view.radio.browse

	found, ok := bs.station()
	if lib == nil || db == nil || !ok {
		return nil
	}

	entry, details := stations.Listed(&found)
	adder := bs.finder.adder

	return m.run(func(ctx context.Context) tea.Msg {
		station, err := keptStation(ctx, db, adder, &entry, details)
		fav := favorites.FromStation(&station)

		switch {
		case errors.Is(err, stations.ErrExists):
			return browseAddedMsg{err: err, name: entry.Name}
		case err != nil:
			return favoriteToggledMsg{err: err, fav: fav, stream: "", added: false}
		default:
			return toggle(ctx, lib, &fav)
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

// favoriteStreams returns the stream addresses of the favorite stations, which Browse marks.
//
// Parameters:
//   - listed: the stations the Radio view lists.
//
// Returns:
//   - map[string]bool: true for each favorite station's stream address.
func favoriteStreams(listed []radioStation) map[string]bool {
	streams := make(map[string]bool, len(listed))

	for i := range listed {
		if listed[i].favorite {
			streams[listed[i].url] = true
		}
	}

	return streams
}

// browseFavorite reports whether a station Browse found is a favorite: one of the favorite
// stations has its stream address.
//
// Parameters:
//   - found: the station.
//   - streams: the favorite stations' stream addresses.
//
// Returns:
//   - bool: whether it is.
func browseFavorite(found *browser.Station, streams map[string]bool) bool {
	return streams[found.StreamURL()]
}

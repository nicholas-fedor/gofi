// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favoriteStreams returns the stream addresses of the favorite stations, which Browse marks.
//
// Returns:
//   - map[string]bool: true for each favorite station's stream address.
func (s *State) favoriteStreams() map[string]bool {
	streams := make(map[string]bool, len(s.stations))

	for i := range s.stations {
		if s.stations[i].Favorite {
			streams[s.stations[i].URL] = true
		}
	}

	return streams
}

// Focused returns the row the shared keys act on: the station under the list's cursor, or while
// Browse shows, the station under its cursor that the directory lists.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a station.
func (s *State) Focused() (view.Row, bool) {
	row := view.RowOf(favorites.KindStation)

	if s.browse.Showing() {
		found, ok := s.browse.Station()
		if !ok {
			return view.Row{}, false
		}

		row.Found = &found

		return row, true
	}

	listed, ok := s.station()
	if !ok {
		return view.Row{}, false
	}

	row.Station = &stations.Station{
		Added: time.Time{}, Name: listed.Name, URL: listed.URL, Genre: listed.Genre, Codec: listed.Codec,
		Country: listed.Country, Description: "", Homepage: "", Logo: listed.Logo, UUID: "", ID: listed.ID,
		Kbps: listed.Kbps, Variable: listed.Variable,
	}

	return row, true
}

// Art returns no art tiles, since the Radio view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's place: its title, then Browse while it shows.
//
// Returns:
//   - []string: the place.
func (s *State) Crumbs() []string {
	if s.browse.Showing() {
		return []string{title, browse.Title}
	}

	return []string{title}
}

// Marked appends no keys, since the Radio view shows no favorite's mark.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys as they are.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return keys
}

// Menu reports whether a picker's menu of Browse shows.
//
// Returns:
//   - bool: whether it does.
func (s *State) Menu() bool {
	return s.browse.Picking()
}

// Typing reports whether Browse shows with the focus in its search field.
//
// Returns:
//   - bool: whether it does.
func (s *State) Typing() bool {
	return s.browse.Typing()
}

// station returns the station under the list's cursor.
//
// Returns:
//   - Station: the station.
//   - bool: whether the cursor is on one.
func (s *State) station() (listedStation, bool) {
	if s.pos.Cursor >= len(s.stations) {
		return listedStation{}, false
	}

	return s.stations[s.pos.Cursor], true
}

// stationRow returns a station the user added as the Radio view lists it, with what decodes its
// stream. It is no favorite until the caller marks it one.
//
// Parameters:
//   - station: the station, as the store keeps it.
//   - decoder: what decodes its stream.
//
// Returns:
//   - Station: the row.
func stationRow(station *stations.Station, decoder ffmpeg.Support) listedStation {
	return listedStation{
		Name: station.Name, URL: station.URL, Genre: station.Genre, Codec: station.Codec,
		Country: station.Country, Logo: station.Logo, Kbps: station.Kbps, Decoder: decoder, ID: station.ID,
		Variable: station.Variable, Favorite: false,
	}
}

// stationRows returns the stations the user keeps as the view lists them. The favorites come
// first and then the others, each group in the order the stations come. Each row holds what
// decodes its stream, which follows its codec. Without a lister of the stations, it lists none.
//
// Parameters:
//   - ctx: bounds the queries.
//   - deps: what lists the stations, marks the favorites and tells what decodes them.
//
// Returns:
//   - []Station: the rows.
//   - error: the failure to list the stations or to mark the favorites.
func stationRows(ctx context.Context, deps *Deps) ([]listedStation, error) {
	if deps.Stations == nil {
		return nil, nil
	}

	listed, err := deps.Stations.Stations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	marked, err := library.FavoriteStations(ctx, deps.Favorites, listed)
	if err != nil {
		return nil, err //nolint:wrapcheck // FavoriteStations says what failed.
	}

	rows := make([]listedStation, 0, len(listed))

	for i := range listed {
		row := stationRow(&listed[i], deps.Decoder(listed[i].Codec))

		row.Favorite = marked[listed[i].ID]

		rows = append(rows, row)
	}

	slices.SortStableFunc(rows, func(a, b listedStation) int {
		switch {
		case a.Favorite == b.Favorite:
			return 0
		case a.Favorite:
			return -1
		default:
			return 1
		}
	})

	return rows, nil
}

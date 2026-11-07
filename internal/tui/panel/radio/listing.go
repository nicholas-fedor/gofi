// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
)

// Cursor returns where the cursor is in the list.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.pos.Cursor
}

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

// Browsing reports whether Browse shows in the list's place.
//
// Returns:
//   - bool: whether it does.
func (s *State) Browsing() bool {
	return s.browse.Showing()
}

// Focused returns the row the shared keys act on: the station under the list's cursor, or while
// Browse shows, the station under its cursor that the directory lists.
//
// Returns:
//   - panel.Row: the row.
//   - bool: whether the cursor is on a station.
func (s *State) Focused() (panel.Row, bool) {
	row := panel.RowOf(favorites.KindStation)

	if s.browse.Showing() {
		found, ok := s.browse.Station()
		if !ok {
			return panel.Row{}, false
		}

		row.Found = &found

		return row, true
	}

	listed, ok := s.station()
	if !ok {
		return panel.Row{}, false
	}

	row.Station = &stations.Station{
		Added: time.Time{}, Name: listed.Name, URL: listed.URL, Genre: listed.Genre, Codec: listed.Codec,
		Country: listed.Country, Description: "", Homepage: "", UUID: "", ID: listed.ID, Kbps: listed.Kbps,
		Variable: listed.Variable,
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
	if s.Browsing() {
		return []string{Title, browse.Title}
	}

	return []string{Title}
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

// Loaded reports whether the stations have arrived, or failed to.
//
// Returns:
//   - bool: whether a listing has landed.
func (s *State) Loaded() bool {
	return s.loaded
}

// Stations returns the stations the view lists.
//
// Returns:
//   - []Station: the stations, in display order.
func (s *State) Stations() []Station {
	return slices.Clone(s.stations)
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
func (s *State) station() (Station, bool) {
	if s.pos.Cursor >= len(s.stations) {
		return Station{}, false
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
func stationRow(station *stations.Station, decoder ffmpeg.Support) Station {
	return Station{
		Name: station.Name, URL: station.URL, Genre: station.Genre, Codec: station.Codec,
		Country: station.Country, Kbps: station.Kbps, Decoder: decoder, ID: station.ID, Variable: station.Variable,
		Favorite: false,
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
func stationRows(ctx context.Context, deps *Deps) ([]Station, error) {
	if deps.Stations == nil {
		return nil, nil
	}

	listed, err := deps.Stations.Stations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	marked, err := favoriteStations(ctx, deps.Favorites, listed)
	if err != nil {
		return nil, err
	}

	rows := make([]Station, 0, len(listed))

	for i := range listed {
		row := stationRow(&listed[i], deps.Decoder(listed[i].Codec))

		row.Favorite = marked[listed[i].ID]

		rows = append(rows, row)
	}

	slices.SortStableFunc(rows, func(a, b Station) int {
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

// favoriteStations tells which of the stations are favorites.
//
// Parameters:
//   - ctx: bounds the query.
//   - favs: the favorites, or nil to mark none.
//   - listed: the stations.
//
// Returns:
//   - map[int64]bool: true for the ID of each favorite station.
//   - error: the query failure.
func favoriteStations(ctx context.Context, favs StationFavorites, listed []stations.Station) (map[int64]bool, error) {
	if favs == nil || len(listed) == 0 {
		return map[int64]bool{}, nil
	}

	ids := make([]int64, 0, len(listed))
	for i := range listed {
		ids = append(ids, listed[i].ID)
	}

	marked, err := favs.FavoriteStations(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	return marked, nil
}

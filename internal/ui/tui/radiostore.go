// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// radioStore lists the stations the user added, from the session's store, the favorites first.
type radioStore struct {
	// db is the open store.
	db *store.Store
	// favs are the favorites, which the favorite stations are among, or nil to mark none.
	favs *favorites.Library
	// ff is the ffmpeg decoder, or nil when ffmpeg is not installed. It says what decodes the
	// codecs gofi does not decode itself.
	ff *audio.FFmpeg
}

// radioStore lists the Radio view's stations.
var _ radioLister = radioStore{db: nil, favs: nil, ff: nil}

// Stations returns every station the store holds, the favorites first and then the others, each
// by name, with the details the user gave or the station's stream reported, and what decodes each
// stream. A detail neither one gave stays blank. A model built without a store, as the tests build
// it, lists no stations.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []radioStation: the stations.
//   - error: the query failure.
func (s radioStore) Stations(ctx context.Context) ([]radioStation, error) {
	if s.db == nil {
		return nil, nil
	}

	all, err := stations.List(ctx, s.db)
	if err != nil {
		return nil, err //nolint:wrapcheck // stations errors already say what failed.
	}

	rows := make([]radioStation, 0, len(all))
	for _, station := range all {
		rows = append(rows, radioStation{
			added: station.Added, name: station.Name, url: station.URL, genre: station.Genre, codec: station.Codec,
			country: station.Country, kbps: station.Kbps, decoder: audio.DecoderFor(station.Codec, s.ff),
			id: station.ID, variable: station.Variable, favorite: false,
		})
	}

	return s.favoritesFirst(ctx, rows)
}

// favoritesFirst marks the favorite stations and moves them before the others, each group keeping
// its order.
//
// Parameters:
//   - ctx: bounds the query.
//   - rows: the stations, by name.
//
// Returns:
//   - []radioStation: the stations, the favorites first.
//   - error: the query failure.
func (s radioStore) favoritesFirst(ctx context.Context, rows []radioStation) ([]radioStation, error) {
	if s.favs == nil || len(rows) == 0 {
		return rows, nil
	}

	keys := make([]favorites.Key, 0, len(rows))
	for i := range rows {
		keys = append(keys, stationMark(rows[i].id))
	}

	found, err := s.favs.Is(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	for i := range rows {
		rows[i].favorite = found[keys[i]]
	}

	sortFavoritesFirst(rows)

	return rows, nil
}

// sortFavoritesFirst moves the favorite stations before the others, each group keeping its order.
//
// Parameters:
//   - rows: the stations, which it sorts in place.
func sortFavoritesFirst(rows []radioStation) {
	slices.SortStableFunc(rows, func(a, b radioStation) int {
		switch {
		case a.favorite == b.favorite:
			return 0
		case a.favorite:
			return -1
		default:
			return 1
		}
	})
}

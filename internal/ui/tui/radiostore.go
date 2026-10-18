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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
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

// Stations returns every station the store holds, the favorites first and then the others, each
// by name, with the details the user gave or the station's stream reported, and what decodes each
// stream. A detail neither one gave stays blank. A model built without a store, as the tests build
// it, lists no stations.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []radio.Station: the stations.
//   - error: the query failure.
func (s radioStore) Stations(ctx context.Context) ([]radio.Station, error) {
	if s.db == nil {
		return nil, nil
	}

	all, err := stations.List(ctx, s.db)
	if err != nil {
		return nil, err //nolint:wrapcheck // stations errors already say what failed.
	}

	rows := make([]radio.Station, 0, len(all))
	for i := range all {
		rows = append(rows, radio.Listed(&all[i], audio.DecoderFor(all[i].Codec, s.ff)))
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
//   - []radio.Station: the stations, the favorites first.
//   - error: the query failure.
func (s radioStore) favoritesFirst(ctx context.Context, rows []radio.Station) ([]radio.Station, error) {
	if s.favs == nil || len(rows) == 0 {
		return rows, nil
	}

	keys := make([]favorites.Key, 0, len(rows))
	for i := range rows {
		keys = append(keys, favorites.StationKey(rows[i].ID))
	}

	found, err := s.favs.Is(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	for i := range rows {
		rows[i].Favorite = found[keys[i]]
	}

	sortFavoritesFirst(rows)

	return rows, nil
}

// sortFavoritesFirst moves the favorite stations before the others, each group keeping its order.
//
// Parameters:
//   - rows: the stations, which it sorts in place.
func sortFavoritesFirst(rows []radio.Station) {
	slices.SortStableFunc(rows, func(a, b radio.Station) int {
		switch {
		case a.Favorite == b.Favorite:
			return 0
		case a.Favorite:
			return -1
		default:
			return 1
		}
	})
}

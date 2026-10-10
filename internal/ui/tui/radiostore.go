// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// radioStore lists the stations the user added, from the session's store.
type radioStore struct {
	// db is the open store.
	db *store.Store
	// ff is the ffmpeg decoder, or nil when ffmpeg is not installed. It says what decodes the
	// codecs gofi does not decode itself.
	ff *audio.FFmpeg
}

// radioStore lists the Radio view's stations.
var _ radioLister = radioStore{db: nil, ff: nil}

// Stations returns every station the store holds, by name, with the details the user gave or
// the station's stream reported, and what decodes each stream. A detail neither one gave stays
// blank. A model built without a store, as the tests build it, lists no stations.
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
			name: station.Name, url: station.URL, genre: station.Genre, codec: station.Codec,
			country: station.Country, kbps: station.Kbps, decoder: audio.DecoderFor(station.Codec, s.ff),
			variable: station.Variable,
		})
	}

	return rows, nil
}

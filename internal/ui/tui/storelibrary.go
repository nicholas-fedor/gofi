// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// storeLibrary is the [Library] kept in the session's store.
type storeLibrary struct {
	// db is the open store.
	db *store.Store
}

var (
	_ Library      = storeLibrary{db: nil}
	_ ipc.Resolver = storeLibrary{db: nil}
)

// AlbumTracks returns the tracks of one album from one source in disc and track order.
//
// Parameters:
//   - ctx: bounds the query.
//   - sourceID: the album's source, or 0 for local files.
//   - artist: the album artist.
//   - album: the album title.
//
// Returns:
//   - []library.Track: the tracks.
//   - error: the query failure.
func (l storeLibrary) AlbumTracks(
	ctx context.Context, sourceID int64, artist, album string,
) ([]library.Track, error) {
	tracks, err := library.AlbumTracks(ctx, l.db, sourceID, artist, album)
	if err != nil {
		return nil, fmt.Errorf("list album tracks: %w", err)
	}

	return tracks, nil
}

// Albums returns every album, most recently added first.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []library.Album: the albums.
//   - error: the query failure.
func (l storeLibrary) Albums(ctx context.Context) ([]library.Album, error) {
	albums, err := library.Albums(ctx, l.db)
	if err != nil {
		return nil, fmt.Errorf("list albums: %w", err)
	}

	return albums, nil
}

// Items returns a queue item for each path, with the indexed tags when the library holds the
// file and the file name as its title when it does not.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - paths: the file paths.
//
// Returns:
//   - []playback.Item: the items, in the order of paths.
//   - error: a lookup failure other than a file missing from the index.
func (l storeLibrary) Items(ctx context.Context, paths []string) ([]playback.Item, error) {
	items := make([]playback.Item, 0, len(paths))

	for _, path := range paths {
		track, err := library.TrackAt(ctx, l.db, path)

		switch {
		case errors.Is(err, library.ErrNoTrack):
			items = append(items, local.Item(path))
		case err != nil:
			return nil, fmt.Errorf("look up %s: %w", path, err)
		default:
			items = append(items, trackItem(&track, library.LocalSource))
		}
	}

	return items, nil
}

// Station returns the queue item for the radio station with name.
//
// Parameters:
//   - ctx: bounds the query.
//   - name: the station name.
//
// Returns:
//   - playback.Item: the station, played from its stream URL.
//   - error: [stations.ErrNoStation], or the query failure.
func (l storeLibrary) Station(ctx context.Context, name string) (playback.Item, error) {
	station, err := stations.Find(ctx, l.db, name)
	if err != nil {
		return playback.Item{}, err //nolint:wrapcheck // stations errors already say what failed.
	}

	return playback.Item{
		Source: radio.Name, Ref: station.URL, Title: station.Name, Artist: "", Album: "", Year: 0, Duration: 0,
	}, nil
}

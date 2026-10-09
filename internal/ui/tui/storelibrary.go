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

// storeLibrary resolves the paths and station names of remote commands through the session's
// store.
type storeLibrary struct {
	// db is the open store.
	db *store.Store
}

// storeLibrary resolves what remote commands name.
var _ ipc.Resolver = storeLibrary{db: nil}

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

// trackItem turns an indexed track into a queue item. A local file plays from its path, and a
// remote song plays from its source by its server ID.
//
// Parameters:
//   - track: the indexed track.
//   - source: the key of the track's source, such as "local" or "navidrome:3".
//
// Returns:
//   - playback.Item: the item, with the track's display metadata.
func trackItem(track *library.Track, source string) playback.Item {
	item := local.Item(track.Path)
	if track.SourceID != 0 {
		item.Source, item.Ref = source, track.Ref
	}

	item.Title = track.Title
	item.Artist = track.Artist
	item.Album = track.Album
	item.Year = track.Year
	item.Duration = track.Duration

	return item
}

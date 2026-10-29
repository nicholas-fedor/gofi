// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrNoTrack is returned by [TrackAt] for a path the index does not hold.
var ErrNoTrack = errors.New("track not in the library")

// TrackAt returns the indexed track at path.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the index.
//   - path: the file path.
//
// Returns:
//   - Track: the track.
//   - error: [ErrNoTrack] for a path the index does not hold, or the query failure.
func TrackAt(ctx context.Context, db *store.Store, path string) (Track, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t WHERE t.path = ?`, []byte(path))
	if err != nil {
		return Track{}, fmt.Errorf("find track: %w", err)
	}

	tracks, err := collectTracks(rows)
	if err != nil {
		return Track{}, err
	}

	if len(tracks) == 0 {
		return Track{}, fmt.Errorf("%w: %s", ErrNoTrack, path)
	}

	return tracks[0], nil
}

// Items returns a queue item for each path, as gofi play names the files. An item has the
// indexed tags when the index holds the file, and the file name as its title when it does not.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - paths: the file paths.
//
// Returns:
//   - []playback.Item: the items, in the order of paths.
//   - error: a lookup failure other than a file missing from the index.
func (c *Catalog) Items(ctx context.Context, paths []string) ([]playback.Item, error) {
	items := make([]playback.Item, 0, len(paths))

	for _, path := range paths {
		track, err := TrackAt(ctx, c.db, path)

		switch {
		case errors.Is(err, ErrNoTrack):
			items = append(items, Item(path))
		case err != nil:
			return nil, fmt.Errorf("look up %s: %w", path, err)
		default:
			items = append(items, track.Item())
		}
	}

	return items, nil
}

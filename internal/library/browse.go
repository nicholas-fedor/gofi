// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrNoTrack is returned by [TrackAt] for a path the index does not hold.
var ErrNoTrack = errors.New("track not in the library")

// TrackAt returns the indexed track at path.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the index.
//   - path: the file path, or a remote song's path from [RemotePath].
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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// storeLibrary resolves the paths and station names of remote commands through the session's
// store, and the links they name through the YouTube source.
type storeLibrary struct {
	// db is the open store.
	db *store.Store
	// paste holds the YouTube source that reads the links remote commands name, or is nil
	// while gofi has no YouTube source to hold.
	paste *linkHolder
}

// storeLibrary resolves what remote commands name.
var _ ipc.Resolver = storeLibrary{db: nil, paste: nil}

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
		track, err := local.TrackAt(ctx, l.db, path)

		switch {
		case errors.Is(err, local.ErrNoTrack):
			items = append(items, local.Item(path))
		case err != nil:
			return nil, fmt.Errorf("look up %s: %w", path, err)
		default:
			items = append(items, trackItem(&track))
		}
	}

	return items, nil
}

// Links returns the queue items the links name, from the YouTube source that plays links.
//
// Parameters:
//   - ctx: bounds the runs of yt-dlp.
//   - links: the links, in order.
//
// Returns:
//   - []playback.Item: the items, in order.
//   - int: the index of the one to play first, the start the first link names.
//   - error: errNoLinks while no YouTube source is on, or the first link's failure.
func (l storeLibrary) Links(ctx context.Context, links []string) ([]playback.Item, int, error) {
	paste := l.paste.current()
	if paste == nil {
		return nil, 0, errNoLinks
	}

	var (
		items []playback.Item
		start int
	)

	for i, raw := range links {
		// The source's error names the link's host alone, so it never repeats a signed URL the
		// user pasted.
		tracks, at, err := paste.Link(ctx, raw)
		if err != nil {
			return nil, 0, fmt.Errorf("link %d: %w", i+1, err)
		}

		if i == 0 {
			start = at
		}

		for j := range tracks {
			items = append(items, tracks[j].Item())
		}
	}

	return items, start, nil
}

// Station returns the queue item for the radio station with name.
//
// Parameters:
//   - ctx: bounds the query.
//   - name: the station name.
//
// Returns:
//   - playback.Item: the station, played from its stream URL, with the codec and bitrate known
//     of its stream, as the Radio view plays it.
//   - error: [stations.ErrNoStation], or the query failure.
func (l storeLibrary) Station(ctx context.Context, name string) (playback.Item, error) {
	station, err := stations.Find(ctx, l.db, name)
	if err != nil {
		return playback.Item{}, err //nolint:wrapcheck // stations errors already say what failed.
	}

	return stations.Item(station.Name, station.URL, station.Codec, station.Kbps), nil
}

// trackItem turns an indexed track into a queue item that plays the local file from its path.
//
// Parameters:
//   - track: the indexed track.
//
// Returns:
//   - playback.Item: the item, with the track's display metadata, the ref of its album and its
//     ReplayGain data.
func trackItem(track *local.Track) playback.Item {
	item := local.Item(track.Path)

	item.Title = track.Title
	item.Artist = track.Artist
	item.Album = track.Album
	item.AlbumRef = track.AlbumRef()
	item.Year = track.Year
	item.Duration = track.Duration
	item.Format = track.Format()
	item.Gain = track.Gain

	return item
}

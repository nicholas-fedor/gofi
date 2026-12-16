// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package index

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errNoTrack is returned for a track path that is not in the index.
var errNoTrack = errors.New("track not in the library")

// trackAt returns the indexed track at path.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the index.
//   - path: the file path.
//
// Returns:
//   - Track: the track.
//   - error: an error for a path that is not in the index, or the query failure.
func trackAt(ctx context.Context, db *store.Store, path string) (local.Track, error) {
	rows, err := db.Read().QueryContext(ctx, `
		SELECT `+trackColumns+` FROM tracks t WHERE t.path = ?`, []byte(path))
	if err != nil {
		return local.Track{}, fmt.Errorf("find track: %w", err)
	}

	tracks, err := collectTracks(rows)
	if err != nil {
		return local.Track{}, err
	}

	if len(tracks) == 0 {
		return local.Track{}, fmt.Errorf("%w: %s", errNoTrack, path)
	}

	return tracks[0], nil
}

// FileTracks returns the track of each path, as gofi play names the files. A track has the
// indexed tags when its file is in the index, and the file name as its title when it is not.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - paths: the file paths.
//
// Returns:
//   - []catalog.Track: the tracks, in the order of paths.
//   - error: a lookup failure other than a file missing from the index.
func (c *Catalog) FileTracks(ctx context.Context, paths []string) ([]catalog.Track, error) {
	tracks := make([]catalog.Track, 0, len(paths))

	for _, path := range paths {
		track, err := trackAt(ctx, c.db, path)

		switch {
		case errors.Is(err, errNoTrack):
			tracks = append(tracks, local.FileTrack(path))
		case err != nil:
			return nil, fmt.Errorf("look up %s: %w", path, err)
		default:
			tracks = append(tracks, track.AsTrack())
		}
	}

	return tracks, nil
}

// NewConnection returns the source of the local files, listed under [source.LocalKey]. One
// catalog of the index browses and searches it. The catalog lists its albums in the orders the
// index supports and fetches the covers from the files and their folders. The files open from
// their paths. It is in search, as the search.local setting is by default. The TUI applies the
// setting itself.
//
// Parameters:
//   - db: the index.
//
// Returns:
//   - source.Connection: the source.
func NewConnection(db *store.Store) source.Connection {
	files := NewCatalog(db, source.LocalKey)

	return source.Connection{
		Open: &local.Source{}, Seek: nil, Warm: nil, Report: nil, Live: false,
		Browser: files, Lists: nil, Editor: nil, Searcher: files, Link: nil, Art: files, Artists: files, Tracks: files,
		Avail: nil, File: local.File, Genres: files.genres, Decades: files.decades, Refresh: nil, Mirror: nil,
		Stars: nil,
		Test:  nil, PlayCount: nil, Lyrics: local.Lyrics, Err: nil,
		Sorts: store.AlbumOrders(), Reversible: store.AlbumOrders(),
		ArtistSorts: catalog.ArtistSorts(), TrackSorts: catalog.TrackSorts(), PlaylistSorts: nil,
		Paging: catalog.Paging{Rows: 0, Local: true},
		Key:    source.LocalKey, Name: source.LocalLabel, Kind: source.LocalKey, Label: source.LocalLabel, Host: "",
		Status: source.StatusConnected, InSearch: true, PlaylistsOnly: false,
	}
}

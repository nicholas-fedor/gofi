// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Favorites tells which stations are favorites, as [favorites.Library] does.
type Favorites interface {
	// FavoriteStations reports which of the stations with ids are favorites.
	FavoriteStations(ctx context.Context, ids []int64) (map[int64]bool, error)
}

// Library keeps the radio stations of the running gofi in-process, as gofi radio add, edit,
// remove and import do: it adds, changes, removes and imports them, reads the playlists an
// import names, and lists them with the favorites first.
type Library struct {
	// db is the open store, which holds the stations.
	db *store.Store
	// favs tells which stations are favorites, or is nil to mark none.
	favs Favorites
}

// Listing is a station as a listing of the stations shows it.
type Listing struct {
	// Station is the station.
	Station

	// Favorite reports whether the station is a favorite.
	Favorite bool
}

// maxPlaylist is the most bytes read of a playlist file, far more than a list of stations takes.
const maxPlaylist = 1 << 20

// NewLibrary returns the library of the stations db holds.
//
// Parameters:
//   - db: the open store.
//   - favs: tells which stations are favorites, or nil to mark none.
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store, favs Favorites) *Library {
	return &Library{db: db, favs: favs}
}

// AddStation adds a station through [AddDetailed].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: what is known of the station, such as the genre and the country the user gave.
//
// Returns:
//   - error: [ErrExists], [ErrBadURL] or another refusal, or the write failure.
func (l *Library) AddStation(ctx context.Context, name, rawURL string, details Details) error {
	_, err := AddDetailed(ctx, l.db, name, rawURL, details)

	return err
}

// Find returns the station the user keeps with an ID, as a play or a favorite names it, through
// [FindID].
//
// Parameters:
//   - ctx: bounds the query.
//   - ref: the station's ID.
//
// Returns:
//   - Station: the station.
//   - error: [ErrGone], or another [FindID] failure.
func (l *Library) Find(ctx context.Context, ref string) (Station, error) {
	return FindID(ctx, l.db, ref)
}

// ImportStations adds the stations of a playlist through [AddAll].
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the stations to add.
//
// Returns:
//   - Tally: how many were added and how many left out.
//   - error: [ErrBadURL] or another refusal, or the write failure.
func (l *Library) ImportStations(ctx context.Context, entries []Entry) (Tally, error) {
	return AddAll(ctx, l.db, entries)
}

// Keep returns the station the user added with a stream address, adding it first when the
// stations do not hold it, through [Keep].
//
// Parameters:
//   - ctx: bounds the lookups and the add.
//   - entry: the station's name and stream address.
//   - details: what a directory lists of the station.
//
// Returns:
//   - Station: the station.
//   - error: [ErrExists] for a name another station has, or the lookup or add failure.
func (l *Library) Keep(ctx context.Context, entry *Entry, details Details) (Station, error) {
	return Keep(ctx, l.db, l.AddStation, entry, details)
}

// ReadPlaylist reads the stations of a playlist file, as gofi radio import does. A path that
// starts with ~ starts in the home directory, and a relative one in the working directory.
//
// Parameters:
//   - ctx: ends the read before it starts once canceled.
//   - path: the playlist's path, such as ~/Music/radio/stations.m3u.
//
// Returns:
//   - []Entry: the stations, in playlist order.
//   - error: [ErrNoEntries], a missing file as [os.ErrNotExist] reports it, or the read failure.
func (l *Library) ReadPlaylist(ctx context.Context, path string) ([]Entry, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("read the playlist: %w", err)
	}

	full, err := settings.ExpandPath(strings.TrimSpace(path))
	if err != nil {
		return nil, fmt.Errorf("find the playlist: %w", err)
	}

	file, err := os.Open(full)
	if err != nil {
		return nil, fmt.Errorf("open the playlist: %w", err)
	}

	defer func() { _ = file.Close() }()

	return ReadPlaylist(io.LimitReader(file, maxPlaylist))
}

// RemoveStation removes a station through [Remove].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station's name.
//
// Returns:
//   - error: [ErrNoStation], or the write failure.
func (l *Library) RemoveStation(ctx context.Context, name string) error {
	return Remove(ctx, l.db, name)
}

// Stations returns every station, the favorites first and then the others, each by name, with
// the details the user gave or the station's stream reported. A detail neither one gave stays
// blank.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - []Listing: the stations.
//   - error: the query failure.
func (l *Library) Stations(ctx context.Context) ([]Listing, error) {
	all, err := List(ctx, l.db)
	if err != nil {
		return nil, err
	}

	rows := make([]Listing, 0, len(all))
	for i := range all {
		rows = append(rows, Listing{Station: all[i], Favorite: false})
	}

	return l.favoritesFirst(ctx, rows)
}

// UpdateStation changes a station through [Update].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station's name as it is now.
//   - change: the station's new name, stream URL, genre and country.
//
// Returns:
//   - error: [ErrExists], [ErrBadCountry] or another refusal, or the write failure.
func (l *Library) UpdateStation(ctx context.Context, name string, change Change) error {
	_, err := Update(ctx, l.db, name, change)

	return err
}

// favoritesFirst marks the favorite stations and moves them before the others, each group keeping
// its order.
//
// Parameters:
//   - ctx: bounds the query.
//   - rows: the stations, by name.
//
// Returns:
//   - []Listing: the stations, the favorites first.
//   - error: the query failure.
func (l *Library) favoritesFirst(ctx context.Context, rows []Listing) ([]Listing, error) {
	if l.favs == nil || len(rows) == 0 {
		return rows, nil
	}

	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}

	found, err := l.favs.FavoriteStations(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("find favorite stations: %w", err)
	}

	for i := range rows {
		rows[i].Favorite = found[rows[i].ID]
	}

	slices.SortStableFunc(rows, func(a, b Listing) int {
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

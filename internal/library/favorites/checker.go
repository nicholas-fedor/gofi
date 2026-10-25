// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"fmt"
	"io/fs"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Checker tells which favorites can still play. The library's own reads what the database
// records and the local files, and asks no server, so a server that is down is not taken for
// gone.
type Checker interface {
	// Check returns whether each favorite can still play, in the order of favs.
	//
	// Parameters:
	//   - ctx: bounds the check.
	//   - favs: the favorites.
	//
	// Returns:
	//   - []playlists.Availability: one per favorite.
	//   - error: the check failure.
	Check(ctx context.Context, favs []Favorite) ([]playlists.Availability, error)
}

// StoreChecker tells which favorites can still play from what a database records and the local
// files: a track as a playlist entry can, an album or an artist while its source is there, and a
// station while the station the user added is there, under its ID and with the time it was
// added.
type StoreChecker struct {
	// db is the database.
	db *store.Store
	// tracks tells which tracks can still play.
	tracks playlists.Checker
}

var _ Checker = (*StoreChecker)(nil)

// NewChecker returns the check of the favorites in db.
//
// Parameters:
//   - db: the database.
//   - stat: reads a local file's details, such as [os.Stat].
//
// Returns:
//   - *StoreChecker: the check.
func NewChecker(db *store.Store, stat func(name string) (fs.FileInfo, error)) *StoreChecker {
	return &StoreChecker{db: db, tracks: playlists.NewChecker(db, stat)}
}

// Check returns whether each favorite can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//   - favs: the favorites.
//
// Returns:
//   - []playlists.Availability: one per favorite.
//   - error: the query failure.
func (c *StoreChecker) Check(ctx context.Context, favs []Favorite) ([]playlists.Availability, error) {
	keys, err := c.accountKeys(ctx)
	if err != nil {
		return nil, err
	}

	added, err := c.stations(ctx)
	if err != nil {
		return nil, err
	}

	found := make([]playlists.Availability, 0, len(favs))
	for i := range favs {
		found = append(found, availability(&favs[i], keys, added))
	}

	err = c.checkTracks(ctx, favs, found)
	if err != nil {
		return nil, err
	}

	return found, nil
}

// accountKeys returns the source keys of the accounts the database keeps, as [accounts.Account.Key] names
// them in the registry.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]bool: the keys.
//   - error: the query failure.
func (c *StoreChecker) accountKeys(ctx context.Context) (map[string]bool, error) {
	accts, err := accounts.List(ctx, c.db)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	keys := make(map[string]bool, len(accts))
	for i := range accts {
		keys[accts[i].Key()] = true
	}

	return keys, nil
}

// checkTracks marks whether each track among favs can still play, as a playlist entry can.
//
// Parameters:
//   - ctx: bounds the check.
//   - favs: the favorites.
//   - found: receives the tracks' marks, at their places in favs.
//
// Returns:
//   - error: the check failure.
func (c *StoreChecker) checkTracks(ctx context.Context, favs []Favorite, found []playlists.Availability) error {
	var (
		items  []playback.Item
		places []int
	)

	for i := range favs {
		if favs[i].Kind == KindTrack {
			items = append(items, playback.Item{
				Source: favs[i].Source, Ref: favs[i].Ref, Title: favs[i].Title, Artist: favs[i].Artist,
				Album: favs[i].Album, AlbumRef: favs[i].AlbumRef, Genre: "", From: media.Origin{Source: "", Ref: ""},
				Format: media.Format{}, Gain: media.Gain{},
				Year: favs[i].Year, Disc: 0, Number: 0, TrackCount: 0, Duration: favs[i].Duration,
			})
			places = append(places, i)
		}
	}

	if len(items) == 0 {
		return nil
	}

	marks, err := c.tracks.Check(ctx, items)
	if err != nil {
		return fmt.Errorf("check tracks: %w", err)
	}

	for j, i := range places {
		found[i] = playlists.SourceGone
		if j < len(marks) {
			found[i] = marks[j]
		}
	}

	return nil
}

// stations returns the IDs of the stations the user added, with when each was added.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - map[string]int64: the time each was added, in Unix seconds, by its ID in decimal.
//   - error: the query failure.
func (c *StoreChecker) stations(ctx context.Context) (map[string]int64, error) {
	rows, err := c.db.Read().QueryContext(ctx, `SELECT id, added FROM radio_stations`)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	defer rows.Close()

	found := make(map[string]int64)

	for rows.Next() {
		var id, added int64

		err = rows.Scan(&id, &added)
		if err != nil {
			return nil, fmt.Errorf("list stations: %w", err)
		}

		found[strconv.FormatInt(id, 10)] = added
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}

	return found, nil
}

// availability tells whether a favorite other than a track can still play: an album or an artist
// while its source is there, and a station while the station the user added is there, under its
// ID and added when the favorite says. A track is marked [playlists.SourceGone] until
// [StoreChecker.checkTracks] marks it.
//
// Parameters:
//   - fav: the favorite.
//   - keys: the source keys of the accounts the database keeps.
//   - added: when each station was added, in Unix seconds, by its ID in decimal.
//
// Returns:
//   - playlists.Availability: whether it can still play.
func availability(fav *Favorite, keys map[string]bool, added map[string]int64) playlists.Availability {
	switch fav.Kind {
	case KindStation:
		at, ok := added[fav.Ref]
		if ok && (fav.StationAdded.IsZero() || at == fav.StationAdded.Unix()) {
			return playlists.Available
		}

		return playlists.Missing
	case KindAlbum, KindArtist:
		if fav.Source == sources.LocalKey || keys[fav.Source] {
			return playlists.Available
		}

		return playlists.SourceGone
	case KindTrack, AnyKind:
		return playlists.SourceGone
	default:
		return playlists.SourceGone
	}
}

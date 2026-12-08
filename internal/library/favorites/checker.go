// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Checker tells which favorites can still play. The library's own reads what the database records
// and the local files. It asks no server, so a server that is down is not taken for gone.
type Checker interface {
	// Check returns whether each favorite can still play, in the order of the favorites passed in.
	//
	// Parameters:
	//   - ctx: bounds the check.
	//   - favs: the favorites.
	//
	// Returns:
	//   - []availability.Availability: one per favorite.
	//   - error: the check failure.
	Check(ctx context.Context, favs []Favorite) ([]availability.Availability, error)
}

// StoreChecker tells which favorites can still play, as an [availability.Checker] finds.
//
// A track can play as a playlist entry can. An album or an artist can play while its source is
// there. A station can play while the station the user added is there, under its ID.
type StoreChecker struct {
	// found tells what can still play.
	found *availability.Checker
}

var _ Checker = (*StoreChecker)(nil)

// NewStoreChecker returns the check of the favorites in db.
//
// Parameters:
//   - db: the database.
//   - stat: reads a local file's details, such as [os.Stat].
//
// Returns:
//   - *StoreChecker: the check.
func NewStoreChecker(db *store.Store, stat func(name string) (fs.FileInfo, error)) *StoreChecker {
	return &StoreChecker{found: availability.New(db, stat)}
}

// Check returns whether each favorite can still play.
//
// Parameters:
//   - ctx: bounds the queries.
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: one per favorite.
//   - error: the query failure.
func (c *StoreChecker) Check(ctx context.Context, favs []Favorite) ([]availability.Availability, error) {
	keys, err := c.found.Sources(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The check says what it could not read.
	}

	stations, err := c.found.Stations(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The check says what it could not read.
	}

	found := make([]availability.Availability, 0, len(favs))
	for i := range favs {
		found = append(found, availabilityOf(&favs[i], keys, stations))
	}

	err = c.checkTracks(ctx, favs, found)
	if err != nil {
		return nil, err
	}

	return found, nil
}

// checkTracks marks whether each track among the favorites can still play, as a playlist entry
// can.
//
// Parameters:
//   - ctx: bounds the check.
//   - favs: the favorites.
//   - found: receives the tracks' marks, at their places among the favorites.
//
// Returns:
//   - error: the check failure.
func (c *StoreChecker) checkTracks(ctx context.Context, favs []Favorite, found []availability.Availability) error {
	var (
		items  []queue.Item
		places []int
	)

	for i := range favs {
		if favs[i].Kind == KindTrack {
			items = append(items, queue.Item{
				Source: favs[i].Source, Ref: favs[i].Ref, Title: favs[i].Title, Artist: favs[i].Artist,
				ArtistRef: favs[i].ArtistRef, Album: favs[i].Album, AlbumRef: favs[i].AlbumRef, Genre: "",
				From: catalog.Origin{Source: "", Ref: ""}, Format: audio.Format{}, Gain: audio.Gain{},
				Year: favs[i].Year, Disc: 0, Number: 0, TrackCount: 0, Duration: favs[i].Duration,
			})
			places = append(places, i)
		}
	}

	if len(items) == 0 {
		return nil
	}

	marks, err := c.found.Check(ctx, items)
	if err != nil {
		return fmt.Errorf("check tracks: %w", err)
	}

	for j, i := range places {
		found[i] = availability.SourceGone
		if j < len(marks) {
			found[i] = marks[j]
		}
	}

	return nil
}

// availabilityOf tells whether a favorite other than a track can still play. An album or an artist
// can play while its source is there. A station can play while the station the user added is there,
// under its ID. A track is marked [availability.SourceGone] until the checker checks it, as
// it checks a playlist entry.
//
// Parameters:
//   - fav: the favorite.
//   - keys: the keys of the sources gofi has, the local files among them.
//   - stations: the IDs of the stations the user added, in decimal.
//
// Returns:
//   - availability.Availability: whether it can still play.
func availabilityOf(fav *Favorite, keys, stations map[string]bool) availability.Availability {
	switch fav.Kind {
	case KindStation:
		if stations[fav.Ref] {
			return availability.Available
		}

		return availability.Missing
	case KindAlbum, KindArtist:
		if keys[fav.Source] {
			return availability.Available
		}

		return availability.SourceGone
	case KindTrack, AnyKind:
		return availability.SourceGone
	default:
		return availability.SourceGone
	}
}

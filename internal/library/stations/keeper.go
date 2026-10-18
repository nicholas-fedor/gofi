// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Keeper makes the changes the gofi radio commands ask the running gofi for over its socket,
// and calls changed after each one, so what lists the stations can list them again. It also
// finds the stations gofi play names.
type Keeper struct {
	// db is the open store, which holds the stations.
	db *store.Store
	// changed hears of every change that went through.
	changed func()
}

// NewKeeper returns a keeper of the stations db holds.
//
// Parameters:
//   - db: the open store.
//   - changed: hears of every change that went through.
//
// Returns:
//   - *Keeper: the keeper.
func NewKeeper(db *store.Store, changed func()) *Keeper {
	return &Keeper{db: db, changed: changed}
}

// AddStation adds a station with the details the user gave, and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: the genre and country the user gave, each "" when not given.
//
// Returns:
//   - Station: the station added.
//   - error: [ErrExists] or another refusal, or the write failure.
func (k *Keeper) AddStation(ctx context.Context, name, rawURL string, details Details) (Station, error) {
	station, err := AddDetailed(ctx, k.db, name, rawURL, details)
	if err != nil {
		return Station{}, err
	}

	k.changed()

	return station, nil
}

// ImportStations adds the stations of a playlist, leaving out each whose name a station has,
// and tells of the change when it added any.
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the playlist's stations.
//
// Returns:
//   - Tally: how many were added and how many left out.
//   - error: [ErrBadURL] or another refusal, or the write failure.
func (k *Keeper) ImportStations(ctx context.Context, entries []Entry) (Tally, error) {
	tally, err := AddAll(ctx, k.db, entries)
	if tally.Added > 0 {
		k.changed()
	}

	return tally, err
}

// RemoveStation removes a station, and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//
// Returns:
//   - error: [ErrNoStation], or the write failure.
func (k *Keeper) RemoveStation(ctx context.Context, name string) error {
	err := Remove(ctx, k.db, name)
	if err != nil {
		return err
	}

	k.changed()

	return nil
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
//   - error: [ErrNoStation], or the query failure.
func (k *Keeper) Station(ctx context.Context, name string) (playback.Item, error) {
	station, err := Find(ctx, k.db, name)
	if err != nil {
		return playback.Item{}, err
	}

	return Item(station.Name, station.URL, station.Codec, station.Kbps), nil
}

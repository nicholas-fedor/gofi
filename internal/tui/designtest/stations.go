// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// Stations is a station editor that records what it is asked and answers from memory, as the
// Radio boards' library does.
type Stations struct {
	// AddErr fails AddStation when set.
	AddErr error
	// UpdateErr fails UpdateStation when set.
	UpdateErr error
	// RemoveErr fails RemoveStation when set.
	RemoveErr error
	// ReadErr fails ReadPlaylist when set.
	ReadErr error
	// ImportErr fails ImportStations when set.
	ImportErr error
	// Playlist is what ReadPlaylist returns.
	Playlist []stations.Entry
	// Added records each station added, as name=url.
	Added []string
	// Details records the details of each station added, in order.
	Details []stations.Details
	// Updates records each update, in order.
	Updates []StationUpdate
	// Removed records the name of each station removed.
	Removed []string
	// Reads records the path of each read.
	Reads []string
	// Imported records the entries of each import.
	Imported [][]stations.Entry
	// mu guards the records.
	mu sync.Mutex
}

// StationUpdate is one update a [Stations] editor was asked for.
type StationUpdate struct {
	// Was is the station's name before the update.
	Was string
	// Change is the update.
	Change stations.Change
}

// ImportPath is the playlist the Import M3U/PLS board names.
const ImportPath = "~/Music/radio/stations.m3u"

// NewStations returns an editor that refuses nothing and reads an empty playlist.
//
// Returns:
//   - *Stations: the editor.
func NewStations() *Stations {
	return &Stations{
		AddErr: nil, UpdateErr: nil, RemoveErr: nil, ReadErr: nil, ImportErr: nil, Playlist: nil, Added: nil,
		Details: nil, Updates: nil, Removed: nil, Reads: nil, Imported: nil, mu: sync.Mutex{},
	}
}

// ImportPlaylist returns the stations of the playlist the Import M3U/PLS board reads, the last
// two of which the Radio board lists already.
//
// Returns:
//   - []stations.Entry: the stations, in playlist order.
func ImportPlaylist() []stations.Entry {
	return []stations.Entry{
		{Name: "SomaFM · Secret Agent", URL: "https://ice1.somafm.com/secretagent-128-mp3"},
		{Name: "SomaFM · Lush", URL: "https://ice1.somafm.com/lush-128-mp3"},
		{Name: "Radio Paradise · Mellow Mix", URL: "https://stream.radioparadise.com/mellow-128"},
		{Name: "NTS Radio 2", URL: "https://stream-relay-geo.ntslive.net/stream2"},
		{Name: "SomaFM · Groove Salad", URL: "https://ice1.somafm.com/groovesalad-128-mp3"},
		{Name: "KEXP 90.3", URL: "https://kexp.streamguys1.com/kexp160.aac"},
	}
}

// AddStation records the station and returns it, or AddErr.
//
// Parameters:
//   - name: the station's name.
//   - rawURL: its stream URL.
//   - details: the details known of it.
//
// Returns:
//   - stations.Station: the station, with its name and stream address.
//   - error: AddErr.
func (f *Stations) AddStation(
	_ context.Context, name, rawURL string, details stations.Details,
) (stations.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Added = append(f.Added, name+"="+rawURL)
	f.Details = append(f.Details, details)

	if f.AddErr != nil {
		return stations.Station{}, f.AddErr
	}

	var station stations.Station

	station.Name, station.URL = name, rawURL

	return station, nil
}

// Find finds no station, since the fake keeps none.
//
// Returns:
//   - stations.Station: the zero station.
//   - error: always [stations.ErrGone].
func (*Stations) Find(context.Context, string) (stations.Station, error) {
	return stations.Station{}, stations.ErrGone
}

// ImportStations records the entries and counts them all added, or returns ImportErr.
//
// Parameters:
//   - entries: the stations to add.
//
// Returns:
//   - stations.Tally: every entry added.
//   - error: ImportErr.
func (f *Stations) ImportStations(_ context.Context, entries []stations.Entry) (stations.Tally, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Imported = append(f.Imported, entries)

	if f.ImportErr != nil {
		return stations.Tally{Added: 0, Skipped: 0}, f.ImportErr
	}

	return stations.Tally{Added: len(entries), Skipped: 0}, nil
}

// Keep adds the station as AddStation does, and returns it as kept.
//
// Parameters:
//   - ctx: bounds the add.
//   - entry: the station's name and stream address.
//   - details: what a directory lists of the station.
//
// Returns:
//   - stations.Station: the station, with its name and stream address.
//   - error: AddErr.
func (f *Stations) Keep(
	ctx context.Context, entry *stations.Entry, details stations.Details,
) (stations.Station, error) {
	return f.AddStation(ctx, entry.Name, entry.URL, details)
}

// ReadPlaylist records the path and returns Playlist, or ReadErr.
//
// Parameters:
//   - path: the playlist's path.
//
// Returns:
//   - []stations.Entry: Playlist.
//   - error: ReadErr.
func (f *Stations) ReadPlaylist(_ context.Context, path string) ([]stations.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Reads = append(f.Reads, path)

	if f.ReadErr != nil {
		return nil, f.ReadErr
	}

	return f.Playlist, nil
}

// RemoveStation records the removal and returns RemoveErr.
//
// Parameters:
//   - name: the station's name.
//
// Returns:
//   - error: RemoveErr.
func (f *Stations) RemoveStation(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Removed = append(f.Removed, name)

	return f.RemoveErr
}

// UpdateStation records the update and returns the station as it changed it, or UpdateErr.
//
// Parameters:
//   - name: the station's name before the update.
//   - change: the update.
//
// Returns:
//   - stations.Station: the station, with its new name and stream address.
//   - error: UpdateErr.
func (f *Stations) UpdateStation(
	_ context.Context, name string, change stations.Change,
) (stations.Station, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.Updates = append(f.Updates, StationUpdate{Was: name, Change: change})

	if f.UpdateErr != nil {
		return stations.Station{}, f.UpdateErr
	}

	var station stations.Station

	station.Name, station.URL = change.Name, change.URL

	return station, nil
}

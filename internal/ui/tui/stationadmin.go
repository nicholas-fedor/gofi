// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/settings"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
)

// StationEditor adds, changes and removes the radio stations the Radio view lists, and reads the
// playlists its Import dialog names. Its calls run outside the update loop.
type StationEditor interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) error
	// UpdateStation changes the name, the stream URL, the genre and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) error
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
}

// stationAdder adds the stations the Radio view's Browse finds, through the Radio view's
// editor.
type stationAdder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) error
}

// maxPlaylist is the most bytes read of a playlist file, far more than a list of stations takes.
const maxPlaylist = 1 << 20

// The library admin keeps the stations the Radio view changes. The first run's setup adds the
// stations of the Add station dialog, and the editor those of Browse and of the station dialogs.
var (
	_ StationEditor          = (*libraryAdmin)(nil)
	_ stationAdder           = StationEditor(nil)
	_ stationdialog.Adder    = LibrarySetup(nil)
	_ stationdialog.Adder    = StationEditor(nil)
	_ stationdialog.Editor   = StationEditor(nil)
	_ stationdialog.Remover  = StationEditor(nil)
	_ stationimport.Importer = StationEditor(nil)
)

// UpdateStation changes a station through [stations.Update].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station's name as it is now.
//   - change: the station's new name, stream URL, genre and country.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists] or [stations.ErrBadCountry], or the
//     write failure.
func (a *libraryAdmin) UpdateStation(ctx context.Context, name string, change stations.Change) error {
	_, err := stations.Update(ctx, a.db, name, change)

	return err //nolint:wrapcheck // stations errors already say what failed.
}

// RemoveStation removes a station through [stations.Remove].
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station's name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the write failure.
func (a *libraryAdmin) RemoveStation(ctx context.Context, name string) error {
	return stations.Remove(ctx, a.db, name) //nolint:wrapcheck // stations errors already say what failed.
}

// ReadPlaylist reads the stations of a playlist file, as gofi radio import does. A path that
// starts with ~ starts in the home directory, and a relative one in the working directory.
//
// Parameters:
//   - ctx: ends the read before it starts once canceled.
//   - path: the playlist's path, such as ~/Music/radio/stations.m3u.
//
// Returns:
//   - []stations.Entry: the stations, in playlist order.
//   - error: [stations.ErrNoEntries], a missing file as [os.ErrNotExist] reports it, or the read
//     failure.
func (a *libraryAdmin) ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error) {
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

	return stations.ReadPlaylist(io.LimitReader(file, maxPlaylist)) //nolint:wrapcheck // Its errors say what failed.
}

// ImportStations adds the stations of a playlist through [stations.AddAll].
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the stations to add.
//
// Returns:
//   - stations.Tally: how many were added and how many left out.
//   - error: a stations error such as [stations.ErrBadURL], or the write failure.
func (a *libraryAdmin) ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error) {
	return stations.AddAll(ctx, a.db, entries) //nolint:wrapcheck // stations errors already say what failed.
}

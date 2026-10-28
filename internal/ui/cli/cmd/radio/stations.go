// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// stationKeeper adds and removes stations: the running gofi, or the database of a session the
// command holds.
type stationKeeper interface {
	// AddStation adds a station with the details the user gave, returning the name it was added
	// under.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (string, error)
	// RemoveStation removes the station called name.
	RemoveStation(ctx context.Context, name string) error
	// ImportStations adds the stations of a playlist, leaving out the names a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
}

// sessionStations adds and removes the stations of a session, without a running gofi.
type sessionStations struct {
	// sess is the session, which holds the instance lock.
	sess *session.Session
}

// The running gofi and a session both keep the stations.
var (
	_ stationKeeper = (*ipc.Client)(nil)
	_ stationKeeper = sessionStations{sess: nil}
)

// AddStation adds a station to the session's database.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: the genre and country the user gave.
//
// Returns:
//   - string: the name the station was added under.
//   - error: a stations error such as [stations.ErrExists], or the write failure.
func (s sessionStations) AddStation(
	ctx context.Context, name, rawURL string, details stations.Details,
) (string, error) {
	station, err := stations.NewLibrary(s.sess.Store).AddStation(ctx, name, rawURL, details)
	if err != nil {
		return "", err //nolint:wrapcheck // stations errors already say what failed.
	}

	return station.Name, nil
}

// ImportStations adds the stations of a playlist to the session's database.
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the playlist's stations.
//
// Returns:
//   - stations.Tally: how many were added and how many left out.
//   - error: a stations error such as [stations.ErrBadURL], or the write failure.
func (s sessionStations) ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error) {
	//nolint:wrapcheck // stations errors already say what failed.
	return stations.NewLibrary(s.sess.Store).ImportStations(ctx, entries)
}

// RemoveStation removes a station from the session's database.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the write failure.
func (s sessionStations) RemoveStation(ctx context.Context, name string) error {
	//nolint:wrapcheck // stations errors already say what failed.
	return stations.NewLibrary(s.sess.Store).RemoveStation(ctx, name)
}

// withKeeper runs fn with the stations of a data directory: the running gofi's while one runs,
// or a session's of the command's own otherwise.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: the failures of fn and of closing what it ran with, joined, or the connect or open
//     failure.
func withKeeper(ctx context.Context, dataDir string, fn func(ctx context.Context, keeper stationKeeper) error) error {
	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error { return fn(ctx, sessionStations{sess: sess}) },
	)
}

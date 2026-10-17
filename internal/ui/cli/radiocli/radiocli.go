// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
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

// columnGap is the space between columns of the station list.
const columnGap = 2

// The running gofi and a session both keep the stations.
var (
	_ stationKeeper = (*ipc.Client)(nil)
	_ stationKeeper = sessionStations{sess: nil}
)

// Add records a station with the details the user gave. While gofi runs, the running gofi adds
// it, and its Radio view lists it at once. Otherwise the command adds it to the database under
// the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: the genre and country the user gave, each "" when not given.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists], or the connect, open or write
//     failure.
func Add(ctx context.Context, out io.Writer, dataDir, name, rawURL string, details stations.Details) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper stationKeeper) error {
		added, err := keeper.AddStation(ctx, name, rawURL, details)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return write(out, "Added %s.\n", added)
	})
}

// Import adds every station of an M3U or PLS playlist, skipping names already in use. The
// command reads the playlist itself, so a relative path names a file in its working directory.
// While gofi runs, the running gofi adds the stations, and its Radio view lists them at once.
//
// Parameters:
//   - ctx: bounds connecting, opening and the writes.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - path: the playlist file.
//
// Returns:
//   - error: [stations.ErrNoEntries], or the read, connect, open or write failure.
func Import(ctx context.Context, out io.Writer, dataDir, path string) error {
	entries, err := readPlaylist(path)
	if err != nil {
		return err
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper stationKeeper) error {
		tally, importErr := keeper.ImportStations(ctx, entries)
		if importErr != nil {
			return importErr //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return write(out, "Added %d stations, skipped %d already added.\n", tally.Added, tally.Skipped)
	})
}

// List writes one line per station: its name, genre, codec, bitrate, country code and stream
// URL, with the details nobody has given or reported left blank.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func List(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := stations.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	if len(all) == 0 {
		return write(out, "No stations yet. Add one with gofi radio add.\n")
	}

	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)

	for _, station := range all {
		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", station.Name, station.Genre, station.Codec,
			bitrateText(&station), station.Country, station.URL)
		if err != nil {
			return fmt.Errorf("write stations: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write stations: %w", err)
	}

	return nil
}

// Remove deletes a station. While gofi runs, the running gofi removes it, and it leaves its Radio
// view at once.
//
// Parameters:
//   - ctx: bounds connecting, opening and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the station name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the connect, open or write failure.
func Remove(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper stationKeeper) error {
		err := keeper.RemoveStation(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return write(out, "Removed %s.\n", name)
	})
}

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
	station, err := stations.AddDetailed(ctx, s.sess.Store, name, rawURL, details)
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
	return stations.AddAll(ctx, s.sess.Store, entries) //nolint:wrapcheck // stations errors already say what failed.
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
	return stations.Remove(ctx, s.sess.Store, name) //nolint:wrapcheck // stations errors already say what failed.
}

// bitrateText describes a station's bitrate, such as 128 kbps, or ~900 kbps when it varies.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - string: the bitrate, or "" when unknown.
func bitrateText(station *stations.Station) string {
	switch {
	case station.Kbps <= 0:
		return ""
	case station.Variable:
		return "~" + strconv.Itoa(station.Kbps) + " kbps"
	default:
		return strconv.Itoa(station.Kbps) + " kbps"
	}
}

// readPlaylist reads the stations of an M3U or PLS playlist file.
//
// Parameters:
//   - path: the playlist file.
//
// Returns:
//   - []stations.Entry: the stations, in playlist order.
//   - error: [stations.ErrNoEntries], or the read failure.
func readPlaylist(path string) ([]stations.Entry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open playlist: %w", err)
	}

	defer func() { _ = file.Close() }()

	entries, err := stations.ReadPlaylist(file)
	if err != nil {
		return nil, err //nolint:wrapcheck // stations errors already say what failed.
	}

	return entries, nil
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
	return remotecli.WithOwner(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error { return fn(ctx, client) },
		func(ctx context.Context, sess *session.Session) error { return fn(ctx, sessionStations{sess: sess}) },
	)
}

// write writes a formatted line.
//
// Parameters:
//   - out: where the text goes.
//   - format: the format.
//   - args: the values.
//
// Returns:
//   - error: the write failure.
func write(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format, args...)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

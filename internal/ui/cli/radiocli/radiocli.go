// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// columnGap is the space between columns of the station list.
const columnGap = 2

// Add records a station with the details the user gave.
//
// Parameters:
//   - ctx: bounds the write.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: the genre and country the user gave, each "" when not given.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists], or the write failure.
func Add(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, details stations.Details,
) error {
	station, err := stations.AddDetailed(ctx, sess.Store, name, rawURL, details)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	return write(out, "Added %s.\n", station.Name)
}

// Import adds every station of an M3U or PLS playlist, skipping names already in use.
//
// Parameters:
//   - ctx: bounds the writes.
//   - out: where the result is reported.
//   - sess: the session.
//   - path: the playlist file.
//
// Returns:
//   - error: [stations.ErrNoEntries], or the read or write failure.
func Import(ctx context.Context, out io.Writer, sess *session.Session, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open playlist: %w", err)
	}

	defer func() { _ = file.Close() }()

	entries, err := stations.ReadPlaylist(file)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	added, skipped := 0, 0

	for _, entry := range entries {
		_, err = stations.Add(ctx, sess.Store, entry.Name, entry.URL)

		switch {
		case errors.Is(err, stations.ErrExists):
			skipped++
		case err != nil:
			return err //nolint:wrapcheck // stations errors already say what failed.
		default:
			added++
		}
	}

	return write(out, "Added %d stations, skipped %d already added.\n", added, skipped)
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

// Remove deletes a station.
//
// Parameters:
//   - ctx: bounds the write.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the station name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the write failure.
func Remove(ctx context.Context, out io.Writer, sess *session.Session, name string) error {
	err := stations.Remove(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	return write(out, "Removed %s.\n", name)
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

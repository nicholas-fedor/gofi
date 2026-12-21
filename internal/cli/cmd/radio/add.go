// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"io"
	"strings"

	radioflags "github.com/nicholas-fedor/gofi/internal/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// addStation records a station with the genre and country the user gave. While gofi runs, the
// running gofi adds it, and its Radio view lists it at once. Otherwise the command adds it to
// the database under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening, and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - addFlags: the add flags, with the genre, country, and logo, each "" when not given.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists], or the connect, open, or write failure.
func addStation(
	ctx context.Context, out io.Writer, dataDir, name, rawURL string, addFlags *radioflags.AddFlags,
) error {
	details := stations.Details{
		Genre: addFlags.Genre, Country: addFlags.Country, Codec: "", Homepage: "", Logo: addFlags.Logo, UUID: "",
		Kbps: 0, Variable: false,
	}

	return keep(ctx, out, dataDir, name, rawURL, details)
}

// addPicked adds a station picked from radio-browser.info, with what the directory lists of it.
//
// That is its genre from its first tags, and its country, codec, bitrate, homepage, and UUID. The
// station keeps them so each play of it tells the directory.
//
// The command queries the directory itself. While gofi runs, the running gofi then adds the station
// and its Radio view lists it at once. Otherwise the command adds it to the database under the
// instance lock.
//
// Parameters:
//   - ctx: bounds the request, connecting, opening, and the write.
//   - out: where the result is reported.
//   - finder: finds the station.
//   - dataDir: the data directory override, or "" for the default.
//   - name: what the user calls the station, or "" for the name the directory gives.
//   - addFlags: the add flags, with the station's ID and the genre, country, and logo that replace
//     the listed ones, each "" when not given.
//
// Returns:
//   - error: [directory.ErrUnknownID], [directory.ErrAmbiguousID], the directory's failure, a
//     stations error such as [stations.ErrExists], or the connect, open, or write failure.
func addPicked(
	ctx context.Context, out io.Writer, finder directory.Finder, dataDir, name string, addFlags *radioflags.AddFlags,
) error {
	found, err := finder.Station(ctx, addFlags.FromBrowser)
	if err != nil {
		return err //nolint:wrapcheck // The finder's errors say what failed.
	}

	entry, details := stations.Listed(&found)

	if name = strings.TrimSpace(name); name != "" {
		entry.Name = name
	}

	if addFlags.Genre != "" {
		details.Genre = addFlags.Genre
	}

	if addFlags.Country != "" {
		details.Country = addFlags.Country
	}

	if addFlags.Logo != "" {
		details.Logo = addFlags.Logo
	}

	return keep(ctx, out, dataDir, entry.Name, entry.URL, details)
}

// keep adds a station with whatever keeps the stations and reports the name it was added under.
//
// Parameters:
//   - ctx: bounds connecting, opening, and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the station name.
//   - rawURL: the stream URL.
//   - details: the station's details.
//
// Returns:
//   - error: a stations error such as [stations.ErrExists], or the connect, open, or write failure.
func keep(ctx context.Context, out io.Writer, dataDir, name, rawURL string, details stations.Details) error {
	return withStations(ctx, dataDir, func(ctx context.Context, svc stations.Service) error {
		added, err := svc.AddStation(ctx, name, rawURL, details)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return output.Line(out, "Added %s.\n", added.Name)
	})
}

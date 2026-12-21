// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"io"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// listStations writes one line per station with its name, genre, codec, bitrate, country code, and
// stream URL. The details nobody has given or reported are left blank.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func listStations(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := stations.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	if len(all) == 0 {
		return output.Line(out, "No stations yet. Add one with gofi radio add.\n")
	}

	table := output.NewTable(out)

	for i := range all {
		station := &all[i]
		table.Row(station.Name, station.Genre, station.Codec, bitrateText(station), station.Country, station.URL)
	}

	return table.Flush()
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

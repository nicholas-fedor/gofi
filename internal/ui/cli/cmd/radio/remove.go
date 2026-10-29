// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// removeStation deletes a station. While gofi runs, the running gofi removes it. The station then
// leaves its Radio view at once.
//
// Parameters:
//   - ctx: bounds connecting, opening and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the station name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the connect, open or write failure.
func removeStation(ctx context.Context, out io.Writer, dataDir, name string) error {
	return withStations(ctx, dataDir, func(ctx context.Context, svc stations.Service) error {
		err := svc.RemoveStation(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the stations errors say what failed.
		}

		return output.Line(out, "Removed %s.\n", name)
	})
}

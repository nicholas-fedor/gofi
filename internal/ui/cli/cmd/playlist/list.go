// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// listPlaylists writes one line per playlist with these parts:
//   - its name.
//   - how many entries it holds.
//   - their total length.
//   - when it last changed.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//
// Returns:
//   - error: the query or write failure.
func listPlaylists(ctx context.Context, out io.Writer, sess *session.Session) error {
	all, err := playlists.NewLibrary(sess.Store).List(ctx)
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	if len(all) == 0 {
		return output.Line(out, "No playlists yet. Create one with gofi playlist create.\n")
	}

	table := output.NewTable(out)

	for i := range all {
		table.Row(all[i].Name, tracks(all[i].Count), format.ListLength(all[i].Duration),
			"updated "+all[i].Updated.Format(time.DateOnly))
	}

	return table.Flush()
}

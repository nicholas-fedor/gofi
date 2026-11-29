// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"context"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// listPlaylists writes one line per playlist, in the order named, with these parts:
//   - its name.
//   - how many entries it holds.
//   - their total length.
//   - when it last changed.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the list goes.
//   - sess: the session.
//   - order: the order's name, such as added or tracks, as [playlists.ParseSort] reads it.
//
// Returns:
//   - error: [playlists.ErrBadSort], or the query or write failure.
func listPlaylists(ctx context.Context, out io.Writer, sess *session.Session, order string) error {
	sort, err := playlists.ParseSort(order)
	if err != nil {
		return err //nolint:wrapcheck // The refusal says which orders there are.
	}

	all, err := playlists.NewLibrary(sess.Store, resume.LoadFrom(sess.Store)).List(ctx, sort)
	if err != nil {
		return err //nolint:wrapcheck // playlists errors already say what failed.
	}

	if len(all) == 0 {
		return output.Line(out, "No playlists yet. Create one with gofi playlist create.\n")
	}

	table := output.NewTable(out)

	for i := range all {
		table.Row(all[i].Name, format.Tracks(all[i].Count), format.ListLength(all[i].Duration),
			"updated "+all[i].Updated.Format(time.DateOnly))
	}

	return table.Flush()
}

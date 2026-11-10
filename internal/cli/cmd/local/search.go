// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
)

// searchLimit is how many results search prints.
const searchLimit = 50

// searchLibrary prints the tracks matching query, one per line.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the tracks go.
//   - sess: the session.
//   - query: the words to search for.
//
// Returns:
//   - error: the query or write failure, naming the command.
func searchLibrary(ctx context.Context, out io.Writer, sess *session.Session, query string) error {
	err := printMatches(ctx, out, sess, query)
	if err != nil {
		return fmt.Errorf("local search: %w", err)
	}

	return nil
}

// printMatches prints the tracks matching query, one per line.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the tracks go.
//   - sess: the session.
//   - query: the words to search for.
//
// Returns:
//   - error: the query or write failure.
func printMatches(ctx context.Context, out io.Writer, sess *session.Session, query string) error {
	tracks, err := index.Search(ctx, sess.Store, query, searchLimit)
	if err != nil {
		return fmt.Errorf("search the local files: %w", err)
	}

	for i := range tracks {
		err = output.Line(out, "%s\n", describe(&tracks[i]))
		if err != nil {
			return err
		}
	}

	return nil
}

// describe formats a track as artist - title (album) and its length.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - string: such as Massive Attack - Angel (Mezzanine)  6:19.
func describe(track *local.Track) string {
	line := track.Title
	if track.Artist != "" {
		line = track.Artist + " - " + line
	}

	if track.Album != "" {
		line += " (" + track.Album + ")"
	}

	return line + "  " + format.Clock(track.Duration)
}

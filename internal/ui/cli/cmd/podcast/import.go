// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// importPodcasts adds every feed of an OPML subscription list, such as another podcast app
// exports, leaving out the feeds added already. The command reads the list itself, so a relative
// path names a file in its working directory. While gofi runs, the running gofi fetches the
// feeds. A list with a private feed is then refused, since a private feed's URL never crosses
// gofi's socket. Otherwise the command adds the feeds and keeps the private feeds' URLs in the
// secrets store.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - path: the list's file.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: a summary failure after reporting the feeds that failed, [podcasts.ErrPrivateFeed],
//     [feed.ErrNoFeeds], or the read or connect failure.
func importPodcasts(ctx context.Context, out io.Writer, dataDir, path string, opts *options) error {
	feeds, err := feed.ReadOPMLFile(path)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	return withPodcasts(ctx, dataDir, opts, func(ctx context.Context, svc podcasts.Service) error {
		tally, importErr := svc.Import(ctx, feeds)
		if importErr != nil {
			return importErr //nolint:wrapcheck // The running gofi's errors say what failed.
		}

		for _, failure := range tally.Failed {
			importErr = output.Line(out, "Could not add %s\n", failure)
			if importErr != nil {
				return importErr
			}
		}

		importErr = output.Line(out, "Added %d podcasts, skipped %d already added.\n", tally.Added, tally.Skipped)
		if importErr != nil {
			return importErr
		}

		if len(tally.Failed) > 0 {
			return fmt.Errorf("%w: %d of %d", errSomeFailed, len(tally.Failed), len(feeds))
		}

		return nil
	})
}

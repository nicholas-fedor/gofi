// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// refreshPodcasts fetches the feed of a podcast, or of every podcast when name is "", and
// reports what each refresh found. While gofi runs, the running gofi fetches them. Otherwise the
// command does, opening the secrets store for the private feeds.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the results are reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it or its feed's address, or "" for every podcast.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: [errSomeFailed] after reporting the refreshes that failed, a podcasts error such as
//     [podcasts.ErrNoPodcast], or the connect failure.
func refreshPodcasts(ctx context.Context, out io.Writer, dataDir, name string, opts *options) error {
	return withKeeper(ctx, dataDir, opts, func(ctx context.Context, keeper podcastKeeper) error {
		results, err := keeper.RefreshPodcasts(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the podcasts errors say what failed.
		}

		if len(results) == 0 {
			return output.Line(out, "No podcasts yet. Add one with gofi podcast add.\n")
		}

		failed := 0

		for _, result := range results {
			err = output.Line(out, "%s: %s\n", result.Podcast.Title, refreshText(&result))
			if err != nil {
				return err
			}

			if result.Err != nil {
				failed++
			}
		}

		if failed > 0 {
			return fmt.Errorf("%w: %d of %d", errSomeFailed, failed, len(results))
		}

		return nil
	})
}

// refreshText describes what refreshing one podcast found.
//
// Parameters:
//   - result: the refresh.
//
// Returns:
//   - string: the description, such as 2 new episodes or up to date.
func refreshText(result *podcasts.Refreshed) string {
	switch {
	case result.Err != nil:
		return "could not refresh: " + result.Err.Error()
	case result.New > 0:
		return format.Count(result.New, "new episode", "new episodes")
	default:
		return "up to date"
	}
}

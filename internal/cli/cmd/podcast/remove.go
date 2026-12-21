// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
)

// removePodcast unsubscribes from a podcast with its episodes, and removes a private podcast's URL
// from the secrets store. While gofi runs, the running gofi removes it.
//
// Parameters:
//   - ctx: bounds connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the podcast's title, part of it, or its feed's address.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: a podcasts error such as [podcasts.ErrNoPodcast], or the connect or write failure.
func removePodcast(ctx context.Context, out io.Writer, dataDir, name string, opts *options) error {
	return withPodcasts(ctx, dataDir, opts, func(ctx context.Context, svc podcasts.Service) error {
		podcast, err := svc.Remove(ctx, name)
		if err != nil {
			return err //nolint:wrapcheck // The running gofi's and the podcasts errors say what failed.
		}

		return output.Line(out, "Removed %s.\n", podcast.Title)
	})
}

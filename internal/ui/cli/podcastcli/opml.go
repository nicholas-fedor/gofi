// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nicholas-fedor/gofi/internal/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Exporting subscription lists.
const (
	// stdoutPath names standard output as the file to export to.
	stdoutPath = "-"
	// exportMode keeps an exported list private, since a private feed's address carries a
	// token.
	exportMode = 0o600
)

// Export writes the podcasts as an OPML subscription list, which other podcast apps import, to
// path, or to out for -. The list holds each feed's full address, so the file is readable by the
// owner only.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the result is reported, or the list goes for -.
//   - sess: the session.
//   - path: the file to write, replaced when it exists, or - for out.
//
// Returns:
//   - error: the query or write failure.
func Export(ctx context.Context, out io.Writer, sess *session.Session, path string) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	if path == stdoutPath {
		return podcasts.WriteOPML(out, all, time.Now()) //nolint:wrapcheck // podcasts errors already say what failed.
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, exportMode)
	if err != nil {
		return fmt.Errorf("export podcasts: %w", err)
	}

	err = podcasts.WriteOPML(file, all, time.Now())

	err = errors.Join(err, file.Close())
	if err != nil {
		return fmt.Errorf("export podcasts: %w", err)
	}

	return write(out, "Exported %d podcasts to %s.\n", len(all), path)
}

// Import adds every feed of an OPML subscription list, such as another podcast app exports,
// leaving out the feeds added already. The command reads the list itself, so a relative path
// names a file in its working directory. While gofi runs, the running gofi fetches the feeds.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - path: the list's file.
//
// Returns:
//   - error: [ErrSomeFailed] after reporting the feeds that failed, [podcasts.ErrNoFeeds], or the
//     read or connect failure.
func Import(ctx context.Context, out io.Writer, dataDir, path string) error {
	feeds, err := readList(path)
	if err != nil {
		return err
	}

	return withKeeper(ctx, dataDir, func(ctx context.Context, keeper podcastKeeper) error {
		tally, importErr := keeper.ImportPodcasts(ctx, feeds)
		if importErr != nil {
			return importErr //nolint:wrapcheck // The running gofi's errors say what failed.
		}

		for _, failure := range tally.Failed {
			importErr = write(out, "Could not add %s\n", failure)
			if importErr != nil {
				return importErr
			}
		}

		importErr = write(out, "Added %d podcasts, skipped %d already added.\n", tally.Added, tally.Skipped)
		if importErr != nil {
			return importErr
		}

		if len(tally.Failed) > 0 {
			return fmt.Errorf("%w: %d of %d", ErrSomeFailed, len(tally.Failed), len(feeds))
		}

		return nil
	})
}

// readList reads the feeds of an OPML file.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []podcasts.Outline: the feeds.
//   - error: [podcasts.ErrNoFeeds], or the read failure.
func readList(path string) ([]podcasts.Outline, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open subscription list: %w", err)
	}

	defer func() { _ = file.Close() }()

	feeds, err := podcasts.ReadOPML(file)
	if err != nil {
		return nil, err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	return feeds, nil
}

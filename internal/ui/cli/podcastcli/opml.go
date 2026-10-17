// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcastcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Exporting subscription lists.
const (
	// stdoutPath names standard output as the file to export to.
	stdoutPath = "-"
	// exportMode keeps an exported list readable by the owner only, since a list can hold the
	// private feeds' credentials, and an address of a public feed can still carry something
	// private.
	exportMode = 0o600
)

// Export writes the public podcasts as an OPML subscription list, which other podcast apps
// import, to path, or to out for -, and says how many private feeds it left out, to out after
// the list's file or to warn for -. The file is readable by the owner only.
//
// Parameters:
//   - ctx: bounds the query.
//   - out: where the result is reported, or the list goes for -.
//   - warn: where the private feeds left out are counted for -.
//   - sess: the session.
//   - path: the file to write, replaced when it exists, or - for out.
//
// Returns:
//   - error: the query or write failure.
func Export(ctx context.Context, out, warn io.Writer, sess *session.Session, path string) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	public, left := podcasts.Shareable(all)

	report := out
	if path == stdoutPath {
		report = warn
	}

	err = writeList(out, public, path)
	if err != nil {
		return err
	}

	if left > 0 {
		return write(report, "Left out %s. Export with --with-credentials to write them too.\n",
			privateCount(left))
	}

	return nil
}

// ExportWithCredentials writes every podcast as an OPML subscription list, as [Export] does, the
// private feeds too, with their full URLs from the secrets store, credentials and all. The user
// asked for the list to hold them, so the file is the user's to keep safe. The store opens
// before anything is written.
//
// Parameters:
//   - ctx: bounds the query and the store's calls.
//   - out: where the result is reported, or the list goes for -.
//   - sess: the session.
//   - path: the file to write, replaced when it exists, or - for out.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: the store failure, which names the podcast by title, or the query or write failure.
func ExportWithCredentials(
	ctx context.Context, out io.Writer, sess *session.Session, path string, opts *Options,
) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	_, left := podcasts.Shareable(all)

	if left > 0 {
		creds, openErr := opts.Secrets(ctx, sess)
		if openErr != nil {
			return fmt.Errorf("export podcasts: %w", openErr)
		}

		all, err = podcasts.Revealed(ctx, creds, all)
		if err != nil {
			return fmt.Errorf("export podcasts: %w", err)
		}
	}

	return writeList(out, all, path)
}

// Import adds every feed of an OPML subscription list, such as another podcast app exports,
// leaving out the feeds added already. The command reads the list itself, so a relative path
// names a file in its working directory. While gofi runs, the running gofi fetches the feeds,
// and a list with a private feed is refused, since a private feed's URL never crosses gofi's
// socket. Otherwise the command adds them, keeping the private feeds' URLs in the secrets store.
//
// Parameters:
//   - ctx: bounds connecting, the fetches and the writes.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - path: the list's file.
//   - opts: opens the secrets store.
//
// Returns:
//   - error: [ErrSomeFailed] after reporting the feeds that failed, [ErrPrivateWhileRunning],
//     [podcasts.ErrNoFeeds], or the read or connect failure.
func Import(ctx context.Context, out io.Writer, dataDir, path string, opts *Options) error {
	feeds, err := readList(path)
	if err != nil {
		return err
	}

	return withKeeper(ctx, dataDir, opts, func(ctx context.Context, keeper podcastKeeper) error {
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

// writeList writes podcasts as an OPML subscription list to path, readable by the owner only,
// and reports it to out, or writes the list to out for -.
//
// Parameters:
//   - out: where the result is reported, or the list goes for -.
//   - list: the podcasts, with the addresses the list holds.
//   - path: the file to write, replaced when it exists, or - for out.
//
// Returns:
//   - error: the write failure.
func writeList(out io.Writer, list []podcasts.Podcast, path string) error {
	if path == stdoutPath {
		return podcasts.WriteOPML(out, list, time.Now()) //nolint:wrapcheck // podcasts errors already say what failed.
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, exportMode)
	if err != nil {
		return fmt.Errorf("export podcasts: %w", err)
	}

	err = podcasts.WriteOPML(file, list, time.Now())

	err = errors.Join(err, file.Close())
	if err != nil {
		return fmt.Errorf("export podcasts: %w", err)
	}

	return write(out, "Exported %d podcasts to %s.\n", len(list), path)
}

// privateCount counts private feeds in words.
//
// Parameters:
//   - count: how many.
//
// Returns:
//   - string: such as 1 private feed or 2 private feeds.
func privateCount(count int) string {
	if count == 1 {
		return "1 private feed"
	}

	return strconv.Itoa(count) + " private feeds"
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

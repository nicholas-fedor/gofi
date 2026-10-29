// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// stdoutPath names standard output as the file to export to.
const stdoutPath = "-"

// exportPodcasts writes the public podcasts as an OPML subscription list, which other podcast
// apps import. It writes the list to path, or to out for -. It says how many private feeds it
// left out. That count goes to out after the list's file, or to warn for -. The file is
// readable by the owner only.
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
func exportPodcasts(ctx context.Context, out, warn io.Writer, sess *session.Session, path string) error {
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
		return output.Line(report, "Left out %s. Export with --with-credentials to write them too.\n",
			format.Count(left, "private feed", "private feeds"))
	}

	return nil
}

// exportWithCredentials writes every podcast as an OPML subscription list, to path or to out when
// path is -. The file is readable by the owner only. It writes the private feeds too. Their full
// URLs come from the secrets store, credentials and all. The user asked for the list to hold them,
// so the file is the user's to keep safe. The store opens before anything is written.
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
func exportWithCredentials(
	ctx context.Context, out io.Writer, sess *session.Session, path string, opts *options,
) error {
	all, err := podcasts.List(ctx, sess.Store)
	if err != nil {
		return err //nolint:wrapcheck // podcasts errors already say what failed.
	}

	list, left := podcasts.Shareable(all)

	if left > 0 {
		creds, openErr := opts.openSecrets(ctx, sess)
		if openErr != nil {
			return fmt.Errorf("export podcasts: %w", openErr)
		}

		list, err = podcasts.Revealed(ctx, creds, all)
		if err != nil {
			return fmt.Errorf("export podcasts: %w", err)
		}
	}

	return writeList(out, list, path)
}

// writeList writes the podcasts' feeds as an OPML subscription list to path, readable by the
// owner only. It reports the file to out. For -, it writes the list to out instead.
//
// Parameters:
//   - out: where the result is reported, or the list goes for -.
//   - list: the feeds, with the addresses the list holds.
//   - path: the file to write, replaced when it exists, or - for out.
//
// Returns:
//   - error: the write failure.
func writeList(out io.Writer, list []feed.Outline, path string) error {
	if path == stdoutPath {
		return feed.WriteOPML(out, list, time.Now()) //nolint:wrapcheck // feed errors already say what failed.
	}

	err := feed.WriteOPMLFile(path, list, time.Now())
	if err != nil {
		return fmt.Errorf("export podcasts: %w", err)
	}

	return output.Line(out, "Exported %d podcasts to %s.\n", len(list), path)
}

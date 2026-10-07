// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// Sync copies the songs of one source, or of every source when name is "", into the library.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where each source's song count is reported.
//   - sess: the session.
//   - name: the source name, or "" for all.
//   - opts: the secrets store and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the failures of the sources that did not sync, joined.
func Sync(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *Options) error {
	targets, err := chosen(ctx, sess, name)
	if err != nil {
		return err
	}

	if len(targets) == 0 {
		return write(out, "No sources yet. Add one with gofi source add.\n")
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for i := range targets {
		acct := &targets[i]

		report, syncErr := remote.Sync(ctx, sess.Store, store, acct, opts.HTTP, progressLine(opts.Progress, acct.Name))
		clearLine(opts.Progress)

		if syncErr != nil {
			errs = append(errs, syncErr)

			continue
		}

		err = write(out, "%s\n", summary(acct.Name, &report))
		if err != nil {
			return err
		}
	}

	return errors.Join(errs...)
}

// chosen returns the named source, or every source when name is "".
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - name: the source name, or "".
//
// Returns:
//   - []accounts.Account: the sources.
//   - error: [accounts.ErrNoAccount], or the query failure.
func chosen(ctx context.Context, sess *session.Session, name string) ([]accounts.Account, error) {
	if name == "" {
		return accounts.List(ctx, sess.Store) //nolint:wrapcheck // accounts errors already say what failed.
	}

	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return []accounts.Account{acct}, nil
}

// clearLine erases the progress line.
//
// Parameters:
//   - out: the terminal, or nil.
func clearLine(out io.Writer) {
	if out != nil {
		_, _ = io.WriteString(out, "\r\x1b[K") //nolint:errcheck // Progress output is best effort.
	}
}

// progressLine returns a progress callback that rewrites one line of out with the count.
//
// Parameters:
//   - out: the terminal, or nil for no progress.
//   - name: the source name.
//
// Returns:
//   - remote.Progress: the callback, or nil when out is nil.
func progressLine(out io.Writer, name string) remote.Progress {
	if out == nil {
		return nil
	}

	return func(fetched int) {
		_, _ = fmt.Fprintf(out, "\r%s: fetched %s songs", name, thousands(fetched))
	}
}

// summary describes a finished sync.
//
// Parameters:
//   - name: the source name.
//   - report: what the sync did.
//
// Returns:
//   - string: such as "home: 98,765 songs (12 added, 3 updated, 0 removed)".
func summary(name string, report *remote.SyncReport) string {
	res := &report.Result
	if report.UpToDate {
		return fmt.Sprintf("%s: up to date, %s songs", name, thousands(res.Total))
	}

	return fmt.Sprintf("%s: %s songs (%s added, %s updated, %s removed)", name, thousands(res.Total),
		thousands(res.Added), thousands(res.Updated), thousands(res.Removed))
}

// thousands formats n with commas between groups of three digits.
//
// Parameters:
//   - n: a count, zero or more.
//
// Returns:
//   - string: such as "98,765".
func thousands(n int) string {
	digits := strconv.Itoa(n)
	out := make([]byte, 0, len(digits)+len(digits)/digitGroup)

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%digitGroup == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return string(out)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// ErrNeedsYes is returned for a clear with no terminal to ask on and no --yes.
var ErrNeedsYes = errors.New("clearing the history asks first: pass --yes when no terminal can answer")

// clearHistory deletes every play, once ask says yes. While gofi runs, the running gofi clears
// them.
//
// Parameters:
//   - ctx: bounds the read, connecting and the write.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - ask: asks whether to clear the plays.
//
// Returns:
//   - error: [ErrNeedsYes] from ask, or the read, connect or write failure.
func clearHistory(ctx context.Context, out io.Writer, dataDir string, ask confirm.Func) error {
	total, err := countPlays(ctx, dataDir)
	if err != nil {
		return err
	}

	if total == 0 {
		return output.Line(out, "The history is empty.\n")
	}

	yes, err := ask(fmt.Sprintf("Clear the history of %s? [y/N] ", plays(total)))
	if err != nil {
		return err
	}

	if !yes {
		return output.Line(out, "Kept the history.\n")
	}

	return owner.Through(ctx, dataDir, //nolint:wrapcheck // The command names itself.
		func(ctx context.Context, client *ipc.Client) error {
			return cleared(out)(client.ClearHistory(ctx))
		},
		func(ctx context.Context, sess *session.Session) error {
			return cleared(out)(history.NewLog(sess.Store).Clear(ctx))
		},
	)
}

// cleared reports a clear.
//
// Parameters:
//   - out: where the result is reported.
//
// Returns:
//   - func(int, error) error: takes the clear's results and reports them, or returns its
//     failure.
func cleared(out io.Writer) func(int, error) error {
	return func(n int, err error) error {
		if err != nil {
			return err
		}

		return output.Line(out, "Cleared %s.\n", plays(n))
	}
}

// countPlays reads how many plays there are from the database, alongside a running gofi.
//
// Parameters:
//   - ctx: bounds opening and the query.
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - int: how many plays there are.
//   - error: the open or query failure.
func countPlays(ctx context.Context, dataDir string) (int, error) {
	var total int

	err := owner.LookUp(ctx, dataDir, func(ctx context.Context, sess *session.Session) error {
		page, listErr := history.NewLog(sess.Store).List(ctx, sources.ListQuery{Offset: 0, Limit: 1})

		total = page.Total

		return listErr //nolint:wrapcheck // The history errors say what failed.
	})
	if err != nil {
		return 0, err //nolint:wrapcheck // The lookup's errors say what failed.
	}

	return total, nil
}

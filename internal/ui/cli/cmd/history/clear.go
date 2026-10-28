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
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/session"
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
		func(client *ipc.Client) history.Service { return history.Remote{Client: client} },
		func(_ context.Context, sess *session.Session) history.Service { return history.NewLog(sess.Store) },
		func(ctx context.Context, plays history.Service) error { return clearPlays(ctx, out, plays) },
	)
}

// clearPlays deletes every play through the history, and reports how many there were.
//
// Parameters:
//   - ctx: bounds the write.
//   - out: where the result is reported.
//   - svc: the running gofi's history, or a session's.
//
// Returns:
//   - error: the clear or write failure.
func clearPlays(ctx context.Context, out io.Writer, svc history.Service) error {
	n, err := svc.Clear(ctx)
	if err != nil {
		return err //nolint:wrapcheck // The running gofi's and the history's errors say what failed.
	}

	return output.Line(out, "Cleared %s.\n", plays(n))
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
		page, listErr := history.NewLog(sess.Store).List(ctx, media.ListQuery{Offset: 0, Limit: 1})

		total = page.Total

		return listErr //nolint:wrapcheck // The history errors say what failed.
	})
	if err != nil {
		return 0, err //nolint:wrapcheck // The lookup's errors say what failed.
	}

	return total, nil
}

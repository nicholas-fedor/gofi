// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// play owns a data directory and runs the player on it with the TUI in front until the user
// quits or ctx is canceled, as the root command asks.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func play(ctx context.Context, dataDir, logLevel string) error {
	return own(ctx, dataDir, logLevel, tui.NewEvents(), runTUI)
}

// serve owns a data directory and runs the player on it without the TUI until ctx is canceled,
// as gofi serve asks.
//
// Parameters:
//   - ctx: cancellation for the whole run, such as the stop signal.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func serve(ctx context.Context, dataDir, logLevel string) error {
	return own(ctx, dataDir, logLevel, tui.NewDiscardEvents(), waitForStop)
}

// own owns a data directory and runs the player on it with front in front until front returns.
// The album covers are kept in the art cache, whose fetches in flight end before the session
// closes.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//   - events: tell front of the changes made outside it.
//   - front: runs in front of the player.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func own(ctx context.Context, dataDir, logLevel string, events *tui.Events, front frontend) error {
	sess, err := session.Open(ctx, dataDir)
	if err != nil {
		return fmt.Errorf("start player: %w", err)
	}

	log, stopLog, err := logging.Start(ctx, sess.Dirs.Log(), logLevel)
	if err != nil {
		return errors.Join(err, sess.Close())
	}

	sess.LogStart(&log)

	art, err := covers.New(covers.Options{Dir: sess.Dirs.Art(), Budget: 0, MissTTL: 0, Timeout: 0})
	if err != nil {
		return errors.Join(fmt.Errorf("open the art cache: %w", err), stopLog(), sess.Close())
	}

	err = runPlayer(log.WithContext(ctx), sess, art, &log, events, front)

	// The player has stopped, so every fetch has lost its waiters and ends at once.
	art.Wait()

	if err != nil {
		log.Error().Err(err).Msg("stopped")
	}

	return errors.Join(err, stopLog(), sess.Close())
}

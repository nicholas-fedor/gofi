// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// play takes the instance lock of a data directory and runs the player on it with the TUI in front
// until the user quits or its context is canceled, for the root command.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func play(ctx context.Context, dataDir, logLevel string) error {
	return own(ctx, dataDir, logLevel, &mode{
		events: changes.NewBus(), notices: changes.NewNotices(), stop: nil, front: runTUI,
	})
}

// serve takes the instance lock of a data directory and runs the player on it without a TUI of its
// own until its context is canceled or an attached TUI quits gofi, for gofi serve. Each terminal
// that attaches runs a TUI of its own.
//
// Parameters:
//   - ctx: cancellation for the whole run, such as the stop signal.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func serve(ctx context.Context, dataDir, logLevel string) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	return own(ctx, dataDir, logLevel, &mode{
		events: changes.NewBus(), notices: changes.NewNotices(), stop: stop, front: waitForStop,
	})
}

// own takes the instance lock of a data directory and runs the player on it in a mode until the
// mode's frontend returns. The album covers are kept in the art cache, whose fetches in flight end
// before the session closes.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//   - run: how the player runs.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func own(ctx context.Context, dataDir, logLevel string, run *mode) error {
	sess, err := session.Open(ctx, dataDir)
	if err != nil {
		return fmt.Errorf("start player: %w", err)
	}

	recent := logging.NewRecent()

	log, stopLog, err := logging.Start(ctx, sess.Dirs.Log(), logLevel, recent)
	if err != nil {
		return errors.Join(err, sess.Close())
	}

	sess.LogStart(&log)

	art, err := covers.New(covers.Options{Dir: sess.Dirs.Art(), Budget: 0, MissTTL: 0, Timeout: 0})
	if err != nil {
		return errors.Join(fmt.Errorf("open the art cache: %w", err), stopLog(), sess.Close())
	}

	err = runPlayer(log.WithContext(ctx), sess, art, &log, recent, run)

	// The player has stopped, so every fetch has lost its waiters and ends at once.
	art.Wait()

	// Quitting gofi while it starts is no failure, as with ctrl+c at the prompt for the passphrase.
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		err = nil
	}

	if err != nil {
		log.Error().Err(err).Msg("stopped")
	}

	return errors.Join(err, stopLog(), sess.Close())
}

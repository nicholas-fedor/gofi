// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// RetryInterval is how long a follow waits before trying to reach gofi again.
const RetryInterval = time.Second

// offlineStatus is the status a JSON follow writes while gofi is not running.
const offlineStatus = "offline"

// FollowJSON writes the playback state as one JSON line now and after every change, and an
// object with status offline while gofi is not running. It keeps going across restarts until
// ctx is canceled, which suits status bars.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - out: where the JSON goes.
//
// Returns:
//   - error: nil when ctx was canceled, or the failure that ended the follow.
func FollowJSON(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	offline := ipc.Status{
		Status: offlineStatus, Repeat: "", Error: "", StreamTitle: "", Queue: []ipc.Entry{}, Version: 0, Current: 0,
		PositionMs: 0, DurationMs: 0, Volume: 0, Shuffle: false, Loading: false,
	}

	return follow(ctx, dataDir, retry,
		func(st *ipc.Status) error { return WriteStatusJSON(out, st) },
		func() error { return WriteStatusJSON(out, &offline) })
}

// FollowText writes what is playing now and after every change, and a line saying so while
// gofi is not running. It keeps going across restarts until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - out: where the text goes.
//
// Returns:
//   - error: nil when ctx was canceled, or the failure that ended the follow.
func FollowText(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	return follow(ctx, dataDir, retry,
		func(st *ipc.Status) error { return WriteStatus(out, st) },
		func() error {
			_, err := fmt.Fprintln(out, ipc.ErrNotRunning)
			if err != nil {
				return fmt.Errorf("write status: %w", err)
			}

			return nil
		})
}

// follow streams the state to onState, calling onOffline once each time gofi goes away, and
// reconnects every retry until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - onState: receives each state.
//   - onOffline: reports that gofi is not running.
//
// Returns:
//   - error: nil when ctx was canceled, or a failure other than gofi going away.
func follow(
	ctx context.Context, dataDir string, retry time.Duration,
	onState func(st *ipc.Status) error, onOffline func() error,
) error {
	online := true

	for {
		err := Run(ctx, dataDir, func(ctx context.Context, remote Remote) error {
			online = true

			return remote.Follow(ctx, onState)
		})

		switch {
		case ctx.Err() != nil:
			return nil //nolint:nilerr // Canceling ctx is how a follow ends, so its failure is expected.
		case errors.Is(err, ipc.ErrNotRunning), errors.Is(err, ipc.ErrClosed):
			// gofi quit or has not started yet. Say so once, then wait for it.
		case err != nil:
			return err
		default:
			return nil
		}

		if online {
			online = false

			err = onOffline()
			if err != nil {
				return err
			}
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retry):
		}
	}
}

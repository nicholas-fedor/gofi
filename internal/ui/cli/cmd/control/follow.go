// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// Following the state.
const (
	// retryInterval is how long a follow waits before trying to reach gofi again.
	retryInterval = time.Second
	// offlineStatus is the status a JSON follow writes while gofi is not running.
	offlineStatus = "offline"
)

// followJSON writes the playback state as one JSON line now and after every change, and an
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
func followJSON(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	offline := remote.Status{
		Status: offlineStatus, Repeat: "", Error: "", StreamTitle: "", Entry: nil, Version: 0, QueueVersion: 0,
		Current: 0, PositionMs: 0, DurationMs: 0, QueueLength: 0, Volume: 0, Shuffle: false, Loading: false,
	}

	return follow(ctx, dataDir, retry,
		func(st *remote.Status) error { return writeStatusJSON(out, st) },
		func() error { return writeStatusJSON(out, &offline) })
}

// followText writes what is playing now and after every change, and a line saying so while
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
func followText(ctx context.Context, dataDir string, retry time.Duration, out io.Writer) error {
	return follow(ctx, dataDir, retry,
		func(st *remote.Status) error { return writeStatus(out, st) },
		func() error { return output.Line(out, "%v\n", ipc.ErrNotRunning) })
}

// follow streams the state to onState and reconnects every retry until ctx is canceled. It calls
// onOffline once each time gofi goes away.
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
	onState func(st *remote.Status) error, onOffline func() error,
) error {
	online := true

	for {
		err := owner.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
			online = true

			return remote.Remote{Client: client}.Follow(ctx, onState)
		})

		switch {
		case ctx.Err() != nil:
			return nil //nolint:nilerr // Canceling ctx is how a follow ends, so its failure is expected.
		case errors.Is(err, ipc.ErrNotRunning), errors.Is(err, ipc.ErrClosed):
			// gofi quit or has not started yet. Say so once, then wait for it.
		case err != nil:
			return err //nolint:wrapcheck // The connect and stream failures say what failed.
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

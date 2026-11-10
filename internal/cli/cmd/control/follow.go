// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
)

// offlineStatus is the status a JSON follow writes while gofi is not running.
const offlineStatus = "offline"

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

	return remote.Follow(ctx, dataDir, retry, //nolint:wrapcheck // The write and connect failures say what failed.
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
	return remote.Follow(ctx, dataDir, retry, //nolint:wrapcheck // The write and connect failures say what failed.
		func(st *remote.Status) error { return writeStatus(out, st) },
		func() error { return output.Line(out, "%v\n", ipc.ErrNotRunning) })
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Remote is the running instance as the commands see it.
type Remote interface {
	ipc.Player
	ipc.Editor
	Status(ctx context.Context) (ipc.Status, error)
	Play(ctx context.Context, paths []string, start int) error
	Add(ctx context.Context, paths []string) error
	Remove(ctx context.Context, id uint64) error
	Jump(ctx context.Context, id uint64) error
	Follow(ctx context.Context, fn func(st *ipc.Status) error) error
	PlayStation(ctx context.Context, name string) error
	PlayLinks(ctx context.Context, links []string) error
}

var _ Remote = (*ipc.Client)(nil)

// Run connects to the instance that owns the data directory and runs fn with it.
//
// Parameters:
//   - ctx: bounds connecting and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no instance owns the data directory, or the failures of
//     fn and of closing the connection, joined.
func Run(ctx context.Context, dataDir string, fn func(ctx context.Context, remote Remote) error) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("find socket: %w", err)
	}

	client, err := ipc.Dial(ctx, resolved.Socket())
	if err != nil {
		return err //nolint:wrapcheck // The ipc errors read well as they are, such as "gofi is not running".
	}

	return errors.Join(fn(ctx, client), client.Close())
}

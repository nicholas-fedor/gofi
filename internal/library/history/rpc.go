// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Service clears the plays as gofi history clear asks: the local [Log] of a command that runs
// without gofi, or [Remote] through the running gofi. It has no mock, since a mock of it would
// import this package back, and the tests use the log itself.
//
//mockery:generate: false
type Service interface {
	// Clear deletes every play, and returns how many there were.
	Clear(ctx context.Context) (int, error)
}

// Remote clears the plays of the running gofi over its socket.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// clearedResult is what clearing the history did.
type clearedResult struct {
	// Cleared is how many plays were deleted.
	Cleared int `json:"cleared"`
}

// clearMethod deletes every play.
var clearMethod = ipc.Method[ipc.None, clearedResult]{Name: "history.clear"}

// The log and the running gofi both clear the plays.
var (
	_ Service = (*Log)(nil)
	_ Service = Remote{Client: nil}
)

// Serve registers the history method of the running gofi, which clears the plays of plays.
//
// Parameters:
//   - reg: the server.
//   - plays: the running gofi's plays.
func Serve(reg ipc.Registrar, plays *Log) {
	ipc.Register(reg, clearMethod, func(ctx context.Context, _ ipc.None) (clearedResult, error) {
		cleared, err := plays.Clear(ctx)
		if err != nil {
			return clearedResult{}, fmt.Errorf("clear history: %w", err)
		}

		return clearedResult{Cleared: cleared}, nil
	})
}

// Clear deletes every play of the running gofi's history.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - int: how many plays there were.
//   - error: the call failure.
func (r Remote) Clear(ctx context.Context) (int, error) {
	result, err := ipc.Call(ctx, r.Client, clearMethod, ipc.None{})
	if err != nil {
		return 0, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return result.Cleared, nil
}

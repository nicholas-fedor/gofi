// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// The refusals of the source commands that handle credentials while gofi runs. Credentials never
// cross gofi's socket, so the running gofi's Sources view adds and removes its sources.
var (
	// ErrAddWhileRunning is returned by source add while gofi runs.
	ErrAddWhileRunning = errors.New("already running: add sources from its Sources view, or quit it first")
	// ErrRemoveWhileRunning is returned by source remove while gofi runs.
	ErrRemoveWhileRunning = errors.New("already running: remove sources from its Sources view, or quit it first")
)

// Open opens the session of a source command, which holds the instance lock while the command
// runs. While gofi runs, it holds the lock, and a command that handles credentials fails with
// refusal before it asks for anything.
//
// Parameters:
//   - ctx: bounds opening the session.
//   - dataDir: the data directory override, or "" for the default.
//   - refusal: the error while gofi runs, such as [ErrAddWhileRunning], or nil for the one
//     [session.Open] gives.
//
// Returns:
//   - *session.Session: the session, which the caller closes.
//   - error: refusal, or the open failure.
func Open(ctx context.Context, dataDir string, refusal error) (*session.Session, error) {
	sess, err := session.Open(ctx, dataDir)

	switch {
	case err == nil:
		return sess, nil
	case refusal != nil && errors.Is(err, instance.ErrAlreadyRunning):
		return nil, refusal
	default:
		return nil, fmt.Errorf("source: %w", err)
	}
}

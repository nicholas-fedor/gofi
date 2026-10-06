// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package instance ensures that one gofi owns a data directory at a time.
//
// The owner holds an OS file lock, which the OS releases when the process exits for any reason,
// including a crash or kill -9. No stale lock can survive its owner.
package instance

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofrs/flock"
)

// lockMode keeps the lock file private to the owner.
const lockMode = 0o600

// ErrAlreadyRunning is returned by [Acquire] when another gofi holds the lock.
var ErrAlreadyRunning = errors.New("gofi is already running")

// Lock is a held single-instance lock.
type Lock struct {
	lock *flock.Flock
}

// Acquire takes the lock at path without waiting.
//
// Params:
//   - ctx: checked before trying.
//   - path: the lock file. Its directory must exist.
//
// Returns:
//   - The held lock, or [ErrAlreadyRunning] when another process holds it.
func Acquire(ctx context.Context, path string) (*Lock, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("acquire instance lock: %w", err)
	}

	lock := flock.New(path, flock.SetPermissions(lockMode))

	held, err := lock.TryLock()
	if err != nil {
		return nil, fmt.Errorf("acquire instance lock: %w", err)
	}

	if !held {
		return nil, ErrAlreadyRunning
	}

	return &Lock{lock: lock}, nil
}

// Release gives up the lock. The lock file stays in place for the next owner.
func (l *Lock) Release() error {
	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release instance lock: %w", err)
	}

	return nil
}

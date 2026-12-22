// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package instance

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofrs/flock"
)

// Lock is a held single-instance lock.
type Lock struct {
	lock *flock.Flock
}

// lockMode keeps the lock file private to the owner.
const lockMode = 0o600

// ErrAlreadyRunning is returned by [Acquire] when another gofi holds the lock.
var ErrAlreadyRunning = errors.New("already running")

// Acquire takes the lock at path without waiting.
//
// Parameters:
//   - ctx: checked before trying.
//   - path: the lock file, whose directory must exist.
//
// Returns:
//   - *Lock: the held lock.
//   - error: [ErrAlreadyRunning] when another process holds it, the context's end, or the failure to
//     take it.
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
//
// Returns:
//   - error: the failure to release it.
func (l *Lock) Release() error {
	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release instance lock: %w", err)
	}

	return nil
}

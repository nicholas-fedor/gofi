// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package instance

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestAcquire covers that a lock that is taken cannot be taken a second time, and that the lock
// file is private. It also covers that a released lock can be taken again.
func TestAcquire(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.lock")

	first, err := Acquire(t.Context(), path)
	require.NoError(t, err)

	// File locks belong to the open file. A second open conflicts even in one process.
	_, err = Acquire(t.Context(), path)
	require.ErrorIs(t, err, ErrAlreadyRunning)

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, lockMode, info)

	require.NoError(t, first.Release())

	again, err := Acquire(t.Context(), path)
	require.NoError(t, err, "a released lock can be taken again")
	require.NoError(t, again.Release())
}

// TestAcquireErrors covers taking the lock with a canceled context, which fails with the context's
// error, and a missing directory. That failure is reported as an error other than
// ErrAlreadyRunning.
func TestAcquireErrors(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := Acquire(ctx, filepath.Join(t.TempDir(), "gofi.lock"))
	require.ErrorIs(t, err, context.Canceled)

	_, err = Acquire(t.Context(), filepath.Join(t.TempDir(), "missing", "gofi.lock"))
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrAlreadyRunning)
}

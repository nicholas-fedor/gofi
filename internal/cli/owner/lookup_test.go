// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestLookUp covers a lookup before a change:
//   - a current database, read without the lock.
//   - a database an older gofi wrote, upgraded first with its backup and released.
//   - the same database refused while the older gofi holds the lock, saying how to upgrade it.
func TestLookUp(t *testing.T) {
	t.Parallel()

	read := func(ctx context.Context, sess *session.Session) error {
		_, err := sess.Settings.SampleRate(ctx)

		return err
	}

	t.Run("current", func(t *testing.T) {
		t.Parallel()

		data := t.TempDir()
		sess, err := session.Open(t.Context(), data)
		require.NoError(t, err)

		require.NoError(t, LookUp(t.Context(), data, func(ctx context.Context, looked *session.Session) error {
			_, setErr := looked.Settings.Set(ctx, "ui.mouse", []string{"false"})
			assert.ErrorIs(t, setErr, store.ErrReadOnly, "the lookup only reads")

			return read(ctx, looked)
		}), "the lookup reads beside the gofi holding the lock")
		require.NoError(t, sess.Close())
	})

	t.Run("outdated", func(t *testing.T) {
		t.Parallel()

		data := t.TempDir()
		path := filepath.Join(data, "gofi.db")
		version := storetest.Outdated(t, path)

		require.NoError(t, LookUp(t.Context(), data, read))
		assert.Len(t, storetest.Backups(t, path, version), 1, "the upgrade backs the old schema up")

		resolved, err := dirs.Resolve(data)
		require.NoError(t, err)

		lock, err := instance.Acquire(t.Context(), resolved.Lock())
		require.NoError(t, err, "the lookup released the lock")
		require.NoError(t, lock.Release())
	})

	t.Run("outdated while an older gofi runs", func(t *testing.T) {
		t.Parallel()

		data := t.TempDir()
		path := filepath.Join(data, "gofi.db")
		version := storetest.Outdated(t, path)

		resolved, err := dirs.Resolve(data)
		require.NoError(t, err)

		lock, err := instance.Acquire(t.Context(), resolved.Lock())
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, lock.Release()) })

		err = LookUp(t.Context(), data, read)
		require.ErrorIs(t, err, session.ErrNotUpgraded)
		require.NotErrorIs(t, err, instance.ErrAlreadyRunning)
		assert.Empty(t, storetest.Backups(t, path, version))
	})
}

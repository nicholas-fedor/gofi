// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestThrough covers a command run with whatever owns the data directory:
//   - a session of its own without a running gofi, which it closes afterwards so the lock is
//     free again.
//   - the running gofi while one serves the directory's socket.
//   - the lock's error for a gofi that holds the lock without serving the socket.
func TestThrough(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := func(client *ipc.Client) settings.Service {
		return settings.Remote{Client: client, Registry: settings.Builtin()}
	}
	local := func(_ context.Context, sess *Session) settings.Service { return sess.Settings }
	leave := func(ctx context.Context, cfg settings.Service) error {
		_, err := cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})

		return err
	}

	data := t.TempDir()
	require.NoError(t, Through(ctx, data, remote, local, leave))

	sess, err := Open(ctx, data)
	require.NoError(t, err, "the command's session let go of the lock")

	on, err := settings.Get(ctx, sess.Settings, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on)

	err = Through(ctx, data, remote, local, leave)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	require.NoError(t, sess.Close())

	running := t.TempDir()
	live := newSettings(t)

	serveInstance(t, running, live)

	err = Through(ctx, running, remote,
		func(context.Context, *Session) settings.Service {
			t.Error("the running gofi owns the directory")

			return nil
		},
		leave,
	)
	require.NoError(t, err)

	on, err = settings.Get(ctx, live, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on, "the running gofi made the change")
}

// TestRunning covers a command that needs the running gofi: refused with [ipc.ErrNotRunning]
// when none runs, and run with it while one serves the data directory's socket.
func TestRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	err := Running(ctx, t.TempDir(), func(context.Context, *ipc.Client) error {
		t.Error("no gofi runs")

		return nil
	})
	require.ErrorIs(t, err, ipc.ErrNotRunning)

	running := t.TempDir()
	live := newSettings(t)

	serveInstance(t, running, live)

	require.NoError(t, Running(ctx, running, func(ctx context.Context, client *ipc.Client) error {
		cfg := settings.Remote{Client: client, Registry: settings.Builtin()}
		_, callErr := cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})

		return callErr
	}))

	on, err := settings.Get(ctx, live, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on, "the running gofi made the change")
}

// TestDial covers no gofi running, which is no client and [ipc.ErrNotRunning].
func TestDial(t *testing.T) {
	t.Parallel()

	client, err := Dial(t.Context(), t.TempDir())
	require.ErrorIs(t, err, ipc.ErrNotRunning)
	assert.Nil(t, client)
}

// TestLookUp covers a lookup before a change:
//   - a current database, read without the lock.
//   - a database an older gofi wrote, upgraded first with its backup and released.
//   - the same database refused while the older gofi holds the lock, saying how to upgrade it.
func TestLookUp(t *testing.T) {
	t.Parallel()

	read := func(ctx context.Context, sess *Session) error {
		_, err := sess.Settings.SampleRate(ctx)

		return err
	}

	t.Run("current", func(t *testing.T) {
		t.Parallel()

		data := t.TempDir()
		sess, err := Open(t.Context(), data)
		require.NoError(t, err)

		require.NoError(t, LookUp(t.Context(), data, func(ctx context.Context, looked *Session) error {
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
		require.ErrorIs(t, err, errNotUpgraded)
		require.NotErrorIs(t, err, instance.ErrAlreadyRunning)
		assert.Empty(t, storetest.Backups(t, path, version))
	})
}

// serveInstance plays the running gofi of a data directory. It holds the instance lock, as the
// running gofi does. It serves cfg on the directory's socket until the test ends.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - cfg: the settings the instance reads and changes.
func serveInstance(t *testing.T, dataDir string, cfg *settings.Settings) {
	t.Helper()

	resolved, err := dirs.Resolve(dataDir)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	lock, err := instance.Acquire(t.Context(), resolved.Lock())
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Takeover: nil, Quit: nil, Log: &log})
	settings.Serve(srv, cfg)

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, lock.Release())
	})
}

// newSettings returns settings with the builtin registry, backed by a store in a temporary
// directory that is closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

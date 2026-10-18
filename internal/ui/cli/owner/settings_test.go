// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// serveInstance plays the running gofi of a data directory: it holds the instance lock, as the
// running gofi does, and serves cfg on the directory's socket until the test ends.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - cfg: the settings the instance reads and changes.
func serveInstance(t *testing.T, dataDir string, cfg ipc.Configurer) {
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
	srv := ipc.NewServer(&ipc.ServerOptions{
		Ctrl: ipcmocks.NewMockController(t), Items: ipcmocks.NewMockResolver(t), Settings: cfg, Keeper: ipcmocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, lock.Release())
	})
}

// readTheme reads ui.theme through ReadSettings.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//
// Returns:
//   - string: the theme.
func readTheme(t *testing.T, dataDir string) string {
	t.Helper()

	var theme string

	require.NoError(t, ReadSettings(t.Context(), dataDir, func(ctx context.Context, cfg SettingsReader) error {
		value, err := cfg.Get(ctx, "ui.theme")
		theme = value.Text

		return err
	}))

	return theme
}

// setTheme changes ui.theme through WriteSettings.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - theme: the new theme.
//
// Returns:
//   - error: the failure of WriteSettings.
func setTheme(t *testing.T, dataDir, theme string) error {
	t.Helper()

	return WriteSettings(t.Context(), dataDir, func(ctx context.Context, cfg SettingsWriter) error {
		_, err := cfg.Set(ctx, "ui.theme", []string{theme})

		return err
	})
}

// TestThroughInstance covers the commands reaching the running gofi: a change is written
// through the instance's own settings, whose watchers hear of it, and a read sees the instance's
// value rather than the data directory's database, which the instance here does not use. The
// instance holds the lock, so the commands could not have opened the database themselves.
func TestThroughInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	live := newSettings(t)
	changes := live.Changes(t.Context())

	serveInstance(t, data, live)

	require.NoError(t, setTheme(t, data, "nord"))

	select {
	case <-changes:
	default:
		t.Fatal("the instance's watchers hear of the change")
	}

	theme, err := live.Get(t.Context(), "ui.theme")
	require.NoError(t, err)
	assert.Equal(t, "nord", theme.Text)
	assert.Equal(t, "nord", readTheme(t, data))

	_, err = os.Stat(filepath.Join(data, "gofi.db"))
	require.ErrorIs(t, err, os.ErrNotExist, "the commands never opened the database")
}

// TestWithoutInstance covers the commands while no gofi runs: a read of a data directory
// without a database sees the defaultSettings and creates nothing, a change opens the database under
// the instance lock, and a read sees it from the database without taking the lock, so it works
// while something else holds the lock. A change then fails, since the lock is held and nothing
// answers on the socket.
func TestWithoutInstance(t *testing.T) {
	t.Parallel()

	data := filepath.Join(t.TempDir(), "data")

	assert.Equal(t, "gofi", readTheme(t, data), "no database yet reads the defaults")

	require.NoError(t, ReadSettings(t.Context(), data, func(ctx context.Context, cfg SettingsReader) error {
		values, err := cfg.List(ctx)
		assert.Len(t, values, len(settings.Builtin().Defs()))

		return err
	}))

	_, err := os.Stat(data)
	require.ErrorIs(t, err, os.ErrNotExist, "a read creates nothing")

	require.NoError(t, setTheme(t, data, "nord"))

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)

	lock, err := instance.Acquire(t.Context(), resolved.Lock())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, lock.Release()) })

	assert.Equal(t, "nord", readTheme(t, data), "a read takes no lock")
	require.ErrorIs(t, setTheme(t, data, "gofi"), instance.ErrAlreadyRunning)
}

// TestOpenFailures covers a data directory under a file, which neither a read nor a change can
// open, and a database a newer gofi wrote, which a read refuses.
func TestOpenFailures(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	under := filepath.Join(blocker, "data")
	none := func(context.Context, SettingsReader) error { return nil }

	require.ErrorContains(t, ReadSettings(t.Context(), under, none), "open settings")
	require.ErrorContains(t, setTheme(t, under, "nord"), "open session")

	data := t.TempDir()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	require.NoError(t, sess.Store.Write(t.Context(), func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(t.Context(), "PRAGMA user_version = 9999")

		return execErr
	}))
	require.NoError(t, sess.Close())

	require.ErrorIs(t, ReadSettings(t.Context(), data, none), store.ErrNewerSchema)
}

// TestReadOutdated covers a read of a database an older gofi wrote with no gofi running: the
// read migrates the database under the instance lock, backing the old schema up, and reads it.
// While something else holds the lock, the read refuses with the lock's error and migrates
// nothing.
func TestReadOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	assert.Equal(t, "gofi", readTheme(t, data))
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")

	locked := t.TempDir()
	lockedPath := filepath.Join(locked, "gofi.db")
	lockedVersion := storetest.Outdated(t, lockedPath)

	resolved, err := dirs.Resolve(locked)
	require.NoError(t, err)

	lock, err := instance.Acquire(t.Context(), resolved.Lock())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, lock.Release()) })

	err = ReadSettings(t.Context(), locked, func(context.Context, SettingsReader) error { return nil })
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	assert.Empty(t, storetest.Backups(t, lockedPath, lockedVersion), "nothing was migrated")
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

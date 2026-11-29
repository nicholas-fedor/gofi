// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestOpenReadOnlyNoDatabase covers a data directory gofi has not opened yet:
//   - it reads as an empty one, with every setting at its default.
//   - it refuses writes.
//   - the read creates neither the directory nor the database.
func TestOpenReadOnlyNoDatabase(t *testing.T) {
	t.Parallel()

	data := filepath.Join(t.TempDir(), "never opened")

	reader, err := OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	assert.Equal(t, data, reader.Dirs.Data)

	rate, err := reader.Settings.SampleRate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, settings.SampleRateAuto, rate, "the default")

	_, err = reader.Settings.Set(t.Context(), "audio.sample_rate", []string{"48000"})
	require.ErrorIs(t, err, store.ErrReadOnly)

	require.NoError(t, reader.Close())

	assert.NoDirExists(t, data, "a read creates nothing")
}

// TestOpenReadOnlyAlongsideInstance covers reading while a gofi holds the instance lock:
//   - the read-only session opens without the lock.
//   - it reads what the running gofi wrote.
//   - it refuses writes.
//   - closing it leaves the running gofi's lock held.
func TestOpenReadOnlyAlongsideInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	running, err := Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, running.Close()) })

	_, err = running.Settings.Set(t.Context(), "audio.sample_rate", []string{"48000"})
	require.NoError(t, err)

	reader, err := OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	assert.Equal(t, data, reader.Dirs.Data)

	rate, err := reader.Settings.SampleRate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 48000, rate)

	_, err = reader.Settings.Set(t.Context(), "audio.sample_rate", []string{"44100"})
	require.ErrorIs(t, err, store.ErrReadOnly)

	require.NoError(t, reader.Close())

	_, err = Open(t.Context(), data)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning, "the running gofi keeps its lock")
}

// TestOpenReadOnlyAfterInstance covers reading a data directory no gofi holds:
//   - the database gofi left is read as it is.
//   - the read takes no lock, so a gofi can start while it is open.
//   - once the read closes, the data directory holds the same files as before it.
func TestOpenReadOnlyAfterInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	first, err := Open(t.Context(), data)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	before := listDir(t, data)

	reader, err := OpenReadOnly(t.Context(), data)
	require.NoError(t, err)

	rate, err := reader.Settings.SampleRate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, settings.SampleRateAuto, rate, "the default")

	next, err := Open(t.Context(), data)
	require.NoError(t, err, "a read holds no lock")
	require.NoError(t, next.Close())

	require.NoError(t, reader.Close())

	assert.Equal(t, before, listDir(t, data), "the read leaves the files as they were")
}

// listDir returns the names of the files in a directory, in name order.
//
// Parameters:
//   - t: the test.
//   - dir: the directory.
//
// Returns:
//   - []string: the names.
func listDir(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

// TestOpenReadOnlyBadDatabase covers a database path taken by something that is not a
// database, which the read reports.
func TestOpenReadOnlyBadDatabase(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(data, "gofi.db"), []byte("not a database"), 0o600))

	_, err := OpenReadOnly(t.Context(), data)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open session")
}

// TestOpenReadOnlyOutdated covers a database an older gofi wrote, both with no gofi running and
// while a gofi holds the instance lock. The older gofi holds that lock after an upgrade. In both
// cases the read:
//   - refuses with [store.ErrSchemaOutdated].
//   - writes no backup.
//   - leaves the database at its old schema.
//   - leaves the lock as it found it.
func TestOpenReadOnlyOutdated(t *testing.T) {
	t.Parallel()

	for _, locked := range []bool{false, true} {
		t.Run(map[bool]string{false: "no gofi", true: "gofi running"}[locked], func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			path := filepath.Join(data, "gofi.db")
			version := storetest.Outdated(t, path)

			resolved, err := dirs.Resolve(data)
			require.NoError(t, err)
			require.NoError(t, resolved.Ensure())

			if locked {
				lock, lockErr := instance.Acquire(t.Context(), resolved.Lock())
				require.NoError(t, lockErr)
				t.Cleanup(func() { assert.NoError(t, lock.Release()) })
			}

			_, err = OpenReadOnly(t.Context(), data)
			require.ErrorIs(t, err, store.ErrSchemaOutdated)
			require.ErrorIs(t, err, errNotUpgraded)
			require.NotErrorIs(t, err, instance.ErrAlreadyRunning)

			assert.Empty(t, storetest.Backups(t, path, version), "a read migrates nothing")

			_, err = store.OpenReadOnly(t.Context(), path)
			require.ErrorIs(t, err, store.ErrSchemaOutdated, "the database stays at its old schema")

			if !locked {
				lock, lockErr := instance.Acquire(t.Context(), resolved.Lock())
				require.NoError(t, lockErr, "the read leaves the lock free")
				require.NoError(t, lock.Release())
			}
		})
	}
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// fixtureDir is the tagged library fixture shared with the library package.
const fixtureDir = "../../../../sources/local/testdata/music"

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// runTo runs gofi with --data-dir dataDir and args, writing its output to out.
func runTo(t *testing.T, dataDir string, out io.Writer, args ...string) error {
	t.Helper()

	root := cmd.NewRootCmd(accounts.Connector{})
	root.SetArgs(append([]string{"--data-dir", dataDir}, args...))
	root.SetOut(out)
	root.SetErr(io.Discard)

	return root.ExecuteContext(t.Context())
}

// mustRun runs gofi with --data-dir dataDir and args and returns its output.
func mustRun(t *testing.T, dataDir string, args ...string) string {
	t.Helper()

	var out bytes.Buffer
	require.NoError(t, runTo(t, dataDir, &out, args...), "gofi %v", args)

	return out.String()
}

// scannedLibrary returns a data directory whose library.paths holds a copy of the fixture, after
// one scan.
func scannedLibrary(t *testing.T) string {
	t.Helper()

	music := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(music, os.DirFS(fixtureDir)))

	data := t.TempDir()
	mustRun(t, data, "config", "set", "library.paths", music)

	out := mustRun(t, data, "library", "scan")
	assert.Regexp(t, `^4 tracks in \S+: 4 added, 0 updated, 0 removed, 1 failed\n`, out)
	assert.Contains(t, out, "broken.flac")

	return data
}

// TestLibraryScanAndSearch covers scanning the fixture and searching it with one and several
// words.
func TestLibraryScanAndSearch(t *testing.T) {
	t.Parallel()

	data := scannedLibrary(t)

	assert.Equal(t, "Massive Attack - Angel (Mezzanine)  0:00\n",
		mustRun(t, data, "library", "search", "angel"))
	assert.Equal(t, "Massive Attack - Teardrop (Mezzanine)  0:00\n",
		mustRun(t, data, "library", "search", "massive", "tear"))
	assert.Empty(t, mustRun(t, data, "library", "search", "nothing"))
}

// TestLibrarySearchReads covers library search reading without the instance lock: a fresh data
// directory finds nothing and keeps no database, and while gofi runs, which holds the lock, the
// search finds what the index holds.
func TestLibrarySearchReads(t *testing.T) {
	t.Parallel()

	fresh := t.TempDir()

	assert.Empty(t, mustRun(t, fresh, "library", "search", "angel"))
	assert.NoFileExists(t, filepath.Join(fresh, "gofi.db"), "the search creates no database")

	data := scannedLibrary(t)
	ipctest.Serve(t, data, ipcmocks.NewMockKeeper(t))

	assert.Equal(t, "Massive Attack - Angel (Mezzanine)  0:00\n", mustRun(t, data, "library", "search", "angel"),
		"the search reads alongside the running gofi")
}

// TestLibrarySearchOutdated covers library search on a database an older gofi wrote, with no
// gofi running: the search migrates the database under the instance lock, backing the old schema
// up, and reads it.
func TestLibrarySearchOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	assert.Empty(t, mustRun(t, data, "library", "search", "angel"))
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")
}

// TestLibraryErrors covers argument validation, a scan without folders, an unopenable data
// directory and a search whose output cannot be written.
func TestLibraryErrors(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	t.Run("scan takes no arguments", func(t *testing.T) {
		t.Parallel()

		require.Error(t, runTo(t, t.TempDir(), io.Discard, "library", "scan", "extra"))
	})

	t.Run("search needs a query", func(t *testing.T) {
		t.Parallel()

		require.Error(t, runTo(t, t.TempDir(), io.Discard, "library", "search"))
	})

	t.Run("scan without folders", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, t.TempDir(), io.Discard, "library", "scan")
		require.ErrorIs(t, err, local.ErrNoFolders)
		assert.Contains(t, err.Error(), "library scan")
	})

	t.Run("unopenable data directory", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, filepath.Join(blocker, "data"), io.Discard, "library", "scan")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library scan: ")
	})

	t.Run("search write fails", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, scannedLibrary(t), failWriter{}, "library", "search", "angel")
		require.ErrorIs(t, err, errWrite)
		assert.Contains(t, err.Error(), "library search")
	})
}

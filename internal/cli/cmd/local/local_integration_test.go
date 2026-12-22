// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// fixtureDir is the tagged library fixture shared with the library package.
const fixtureDir = "../../../source/local/scan/testdata/music"

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write refuses every write.
//
// Returns:
//   - int: always 0.
//   - error: always the refusal.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// runTo runs gofi with arguments on a data directory and writes its output to a writer.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - out: where the output goes.
//   - args: gofi's arguments.
//
// Returns:
//   - error: the command's failure.
func runTo(t *testing.T, dataDir string, out io.Writer, args ...string) error {
	t.Helper()

	root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", dataDir}, args...))
	root.SetOut(out)
	root.SetErr(io.Discard)

	return root.ExecuteContext(t.Context())
}

// mustRun runs gofi with arguments on a data directory and returns its output.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - args: gofi's arguments.
//
// Returns:
//   - string: the output.
func mustRun(t *testing.T, dataDir string, args ...string) string {
	t.Helper()

	var out bytes.Buffer
	require.NoError(t, runTo(t, dataDir, &out, args...), "gofi %v", args)

	return out.String()
}

// scannedLibrary returns a data directory whose local.paths holds a copy of the fixture, after one
// scan.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the data directory.
func scannedLibrary(t *testing.T) string {
	t.Helper()

	music := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(music, os.DirFS(fixtureDir)))

	data := t.TempDir()
	mustRun(t, data, "config", "set", "local.paths", music)

	out := mustRun(t, data, "local", "scan")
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
		mustRun(t, data, "local", "search", "angel"))
	assert.Equal(t, "Massive Attack - Teardrop (Mezzanine)  0:00\n",
		mustRun(t, data, "local", "search", "massive", "tear"))
	assert.Empty(t, mustRun(t, data, "local", "search", "nothing"))
}

// TestLocalSearchReads covers local search reading without the instance lock. A fresh data
// directory finds nothing and keeps no database. While gofi runs and holds the lock, the search
// finds what is in the index.
func TestLocalSearchReads(t *testing.T) {
	t.Parallel()

	fresh := t.TempDir()

	assert.Empty(t, mustRun(t, fresh, "local", "search", "angel"))
	assert.NoFileExists(t, filepath.Join(fresh, "gofi.db"), "the search creates no database")

	data := scannedLibrary(t)
	ipctest.Serve(t, data)

	assert.Equal(t, "Massive Attack - Angel (Mezzanine)  0:00\n", mustRun(t, data, "local", "search", "angel"),
		"the search reads alongside the running gofi")
}

// TestLocalSearchOutdated covers local search on a database an older gofi wrote. The search refuses
// and says how to upgrade the database, migrating nothing.
func TestLocalSearchOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	err := runTo(t, data, io.Discard, "local", "search", "angel")
	require.ErrorContains(t, err, "start gofi to upgrade the database")
	assert.Empty(t, storetest.Backups(t, path, version), "a read migrates nothing")
}

// TestLibraryErrors covers these failures:
//   - argument validation.
//   - a scan without folders.
//   - a data directory that cannot be opened.
//   - a search whose output cannot be written.
func TestLibraryErrors(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	t.Run("scan takes no arguments", func(t *testing.T) {
		t.Parallel()

		require.Error(t, runTo(t, t.TempDir(), io.Discard, "local", "scan", "extra"))
	})

	t.Run("search needs a query", func(t *testing.T) {
		t.Parallel()

		require.Error(t, runTo(t, t.TempDir(), io.Discard, "local", "search"))
	})

	t.Run("scan without folders", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, t.TempDir(), io.Discard, "local", "scan")
		require.EqualError(t, err, "local scan: no music folders, set local.paths with gofi config set")
	})

	t.Run("unopenable data directory", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, filepath.Join(blocker, "data"), io.Discard, "local", "scan")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "local scan: ")
	})

	t.Run("search write fails", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, scannedLibrary(t), failWriter{}, "local", "search", "angel")
		require.ErrorIs(t, err, errWrite)
		assert.Contains(t, err.Error(), "local search")
	})
}

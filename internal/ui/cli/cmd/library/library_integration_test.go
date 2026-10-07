// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/librarycli"
)

// fixtureDir is the tagged library fixture shared with the library package.
const fixtureDir = "../../../../library/testdata/music"

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// TestMain points HOME and the XDG base directories at a temporary directory, so sessions and
// the OS music folder never resolve inside the real home directory. The music folder it implies
// does not exist.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-library-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for key, dir := range map[string]string{
		"HOME":            home,
		"XDG_DATA_HOME":   filepath.Join(home, "data"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_CACHE_HOME":  filepath.Join(home, "cache"),
		"XDG_STATE_HOME":  filepath.Join(home, "state"),
		"XDG_MUSIC_DIR":   filepath.Join(home, "Music"),
	} {
		_ = os.Setenv(key, dir)
	}

	xdg.Reload()

	code := m.Run()

	_ = os.RemoveAll(home)

	os.Exit(code)
}

// runTo runs gofi with --data-dir dataDir and args, writing its output to out.
func runTo(t *testing.T, dataDir string, out io.Writer, args ...string) error {
	t.Helper()

	root := cmd.NewRootCmd()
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
		require.ErrorIs(t, err, librarycli.ErrNoFolders)
		assert.Contains(t, err.Error(), "library scan")
	})

	t.Run("unopenable data directory", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, filepath.Join(blocker, "data"), io.Discard, "library", "scan")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library: ")
	})

	t.Run("search write fails", func(t *testing.T) {
		t.Parallel()

		err := runTo(t, scannedLibrary(t), failWriter{}, "library", "search", "angel")
		require.ErrorIs(t, err, errWrite)
		assert.Contains(t, err.Error(), "library search")
	})
}

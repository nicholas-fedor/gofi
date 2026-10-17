// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package librarycli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// fixtureDir is the tagged library fixture shared with the library package.
const fixtureDir = "../../../library/testdata/music"

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// openSession opens a session on a fresh data directory and closes it when the test ends.
func openSession(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	return sess
}

// copyFixture copies the library fixture into a temporary folder and returns its path.
func copyFixture(t *testing.T) string {
	t.Helper()

	dst := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(dst, os.DirFS(fixtureDir)))

	return dst
}

// scanSession scans the music folders of a session, as Scan does without a running gofi, with
// the progress left out.
//
// Parameters:
//   - t: the test.
//   - out: where the summary goes.
//   - sess: the session.
//
// Returns:
//   - error: the scan or print failure.
func scanSession(t *testing.T, out io.Writer, sess *session.Session) error {
	t.Helper()

	start := time.Now()

	return scanWith(t.Context(), out, sessionScanner{sess: sess}, newProgressPrinter(io.Discard, start), start)
}

// setPaths stores paths as library.paths.
func setPaths(t *testing.T, sess *session.Session, paths ...string) {
	t.Helper()

	_, err := sess.Settings.Set(t.Context(), "library.paths", paths)
	require.NoError(t, err)
}

// TestScan covers a scan of the fixture with a missing folder: the summary counts the four
// readable tracks, the broken file is reported as an error and the missing folder is listed.
func TestScan(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	music := copyFixture(t)
	missing := filepath.Join(t.TempDir(), "gone")
	setPaths(t, sess, music, missing)

	var out bytes.Buffer
	require.NoError(t, scanSession(t, &out, sess))

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	require.Len(t, lines, 3)
	assert.Regexp(t, `^4 tracks in \S+: 4 added, 0 updated, 0 removed, 1 failed$`, lines[0])
	assert.Equal(t, "not found, tracks kept: "+missing, lines[1])
	assert.True(t, strings.HasPrefix(lines[2], "error: "), lines[2])
	assert.Contains(t, lines[2], "broken.flac")

	out.Reset()
	require.NoError(t, scanSession(t, &out, sess))
	assert.Contains(t, out.String(), ": 0 added, 0 updated, 0 removed, 1 failed",
		"a second scan skips unchanged files")
}

// TestScanErrors covers the ways Scan fails before or while printing.
func TestScanErrors(t *testing.T) {
	t.Parallel()

	t.Run("no folders", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.ErrorIs(t, scanSession(t, &out, openSession(t)), library.ErrNoFolders)
		assert.Empty(t, out.String())
	})

	t.Run("closed store", func(t *testing.T) {
		t.Parallel()

		sess, err := session.Open(t.Context(), t.TempDir())
		require.NoError(t, err)
		require.NoError(t, sess.Store.Close())

		err = scanSession(t, &bytes.Buffer{}, sess)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "read library folders")

		_ = sess.Close()
	})

	t.Run("write fails", func(t *testing.T) {
		t.Parallel()

		sess := openSession(t)
		setPaths(t, sess, copyFixture(t))

		require.ErrorIs(t, scanSession(t, failWriter{}, sess), errWrite)
	})
}

// TestScanMusicFallback covers the OS music folder scanned when library.paths is empty, and
// library.paths winning over it once set. It creates and removes the shared music folder, so it
// does not run in parallel.
func TestScanMusicFallback(t *testing.T) {
	music := dirs.Music()
	require.NotEmpty(t, music)
	require.NoError(t, os.CopyFS(music, os.DirFS(fixtureDir)))
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(music)) })

	sess := openSession(t)

	var out bytes.Buffer

	require.NoError(t, scanSession(t, &out, sess))
	assert.Contains(t, out.String(), ": 4 added, 0 updated, 0 removed, 1 failed")

	gone := filepath.Join(t.TempDir(), "gone")
	setPaths(t, sess, gone)

	out.Reset()
	require.NoError(t, scanSession(t, &out, sess))
	assert.Contains(t, out.String(), "not found, tracks kept: "+gone, "library.paths wins over the OS folder")
}

// TestScanNoMusicDir covers an OS that reports no music folder at all. It changes the xdg
// package state, so it does not run in parallel.
func TestScanNoMusicDir(t *testing.T) {
	saved := xdg.UserDirs.Music
	xdg.UserDirs.Music = ""

	t.Cleanup(func() { xdg.UserDirs.Music = saved })

	require.ErrorIs(t, scanSession(t, &bytes.Buffer{}, openSession(t)), library.ErrNoFolders)
}

// TestScanWithoutInstance covers library scan without a running gofi, which opens the data
// directory's session itself and scans under the instance lock.
func TestScanWithoutInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	setPaths(t, sess, copyFixture(t))
	require.NoError(t, sess.Close())

	var out bytes.Buffer

	require.NoError(t, Scan(t.Context(), &out, io.Discard, data))
	assert.Regexp(t, `^4 tracks in \S+: 4 added, 0 updated, 0 removed, 1 failed\n`, out.String())
}

// TestScanWithInstance covers library scan while gofi runs: the running gofi scans, the command
// prints the summary of what it found as without an instance, and a refusal of the running gofi
// reads as its own message.
func TestScanWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().ScanLibrary(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, progress func(found, total int)) (library.Result, error) {
			progress(1, 2)

			return library.Result{
				Errors: []error{errors.New("read /music/broken.flac: bad header")}, Missing: []string{"/gone"},
				Added: 2, Updated: 0, Removed: 1, Unchanged: 3, Failed: 1,
			}, nil
		}).Once()
	keeper.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(library.Result{}, library.ErrNoFolders).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, Scan(t.Context(), &out, io.Discard, data))
	assert.Regexp(t, `^5 tracks in \S+: 2 added, 0 updated, 1 removed, 1 failed\n`+
		`not found, tracks kept: /gone\nerror: read /music/broken.flac: bad header\n$`, out.String())

	err := Scan(t.Context(), &out, io.Discard, data)
	require.Error(t, err)
	assert.Equal(t, library.ErrNoFolders.Error(), err.Error())
}

// TestPrintResult covers the summary, missing folder, error and overflow lines.
func TestPrintResult(t *testing.T) {
	t.Parallel()

	// tests lists scan results and the lines printResult writes for each after 2ms.
	tests := []struct {
		name string
		res  library.Result
		want string
	}{
		{
			name: "counts only",
			res:  library.Result{Added: 1, Updated: 2, Unchanged: 3, Removed: 4},
			want: "6 tracks in 2ms: 1 added, 2 updated, 4 removed, 0 failed\n",
		},
		{
			name: "missing and errors",
			res: library.Result{
				Missing: []string{"/gone"},
				Errors:  []error{errors.New("bad file")},
				Failed:  3,
			},
			want: "0 tracks in 2ms: 0 added, 0 updated, 0 removed, 3 failed\n" +
				"not found, tracks kept: /gone\n" +
				"error: bad file\n" +
				"and 2 more errors\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			require.NoError(t, printResult(&out, &tt.res, 2*time.Millisecond))
			assert.Equal(t, tt.want, out.String())
		})
	}
}

// TestSearch covers printing matches, no matches and a failed search or write.
func TestSearch(t *testing.T) {
	t.Parallel()

	sess := openSession(t)
	setPaths(t, sess, copyFixture(t))
	require.NoError(t, scanSession(t, &bytes.Buffer{}, sess))

	t.Run("matches", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.NoError(t, Search(t.Context(), &out, sess, "angel"))
		assert.Equal(t, "Massive Attack - Angel (Mezzanine)  0:00\n", out.String())
	})

	t.Run("no matches", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.NoError(t, Search(t.Context(), &out, sess, "nothing like this"))
		assert.Empty(t, out.String())
	})

	t.Run("write fails", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, Search(t.Context(), failWriter{}, sess, "massive"), errWrite)
	})
}

// TestSearchClosedStore covers a search that the database rejects.
func TestSearchClosedStore(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	require.NoError(t, sess.Store.Close())

	err = Search(t.Context(), &bytes.Buffer{}, sess, "angel")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "search library")

	_ = sess.Close()
}

// TestDescribe covers the optional artist and album parts and the duration format.
func TestDescribe(t *testing.T) {
	t.Parallel()

	// tests lists tracks and the line describe renders for each.
	tests := []struct {
		name  string
		track library.Track
		want  string
	}{
		{
			name:  "title only",
			track: library.Track{Title: "demo", Duration: 5 * time.Second},
			want:  "demo  0:05",
		},
		{
			name: "full",
			track: library.Track{
				Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
				Duration: 5*time.Minute + 31*time.Second,
			},
			want: "Massive Attack - Teardrop (Mezzanine)  5:31",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, describe(&tt.track))
		})
	}
}

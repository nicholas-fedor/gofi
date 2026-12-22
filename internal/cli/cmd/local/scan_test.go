// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source"
	scanmocks "github.com/nicholas-fedor/gofi/internal/source/local/scan/mocks"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestScan covers a scan of the fixture with a missing folder. The summary counts the four readable
// tracks, reports the broken file as an error, and lists the missing folder.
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

// TestScanErrors covers the ways a scan fails before or while printing.
func TestScanErrors(t *testing.T) {
	t.Parallel()

	t.Run("no folders", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		require.EqualError(t, scanSession(t, &out, openSession(t)), "no music folders, set local.paths with gofi config set")
		assert.Empty(t, out.String())
	})

	t.Run("closed store", func(t *testing.T) {
		t.Parallel()

		sess, err := session.Open(t.Context(), storetest.DataDir(t))
		require.NoError(t, err)
		require.NoError(t, sess.Store.Close())

		err = scanSession(t, &bytes.Buffer{}, sess)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "read local.paths")

		_ = sess.Close()
	})

	t.Run("write fails", func(t *testing.T) {
		t.Parallel()

		sess := openSession(t)
		setPaths(t, sess, copyFixture(t))

		require.ErrorIs(t, scanSession(t, failWriter{}, sess), errWrite)
	})
}

// TestScanMusicFallback covers the OS music folder scanned when local.paths is empty, and
// local.paths winning over it once set. It creates and removes the shared music folder, so it does
// not run in parallel.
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
	assert.Contains(t, out.String(), "not found, tracks kept: "+gone, "local.paths wins over the OS folder")
}

// TestScanNoMusicDir covers an OS that reports no music folder at all. It changes the xdg package
// state, so it does not run in parallel.
func TestScanNoMusicDir(t *testing.T) {
	saved := xdg.UserDirs.Music
	xdg.UserDirs.Music = ""

	t.Cleanup(func() { xdg.UserDirs.Music = saved })

	require.EqualError(t, scanSession(t, &bytes.Buffer{}, openSession(t)), "no music folders, set local.paths with gofi config set")
}

// TestScanWithoutInstance covers local scan without a running gofi, which opens the data
// directory's session itself and scans under the instance lock.
func TestScanWithoutInstance(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	setPaths(t, sess, copyFixture(t))
	require.NoError(t, sess.Close())

	var out bytes.Buffer

	require.NoError(t, scanLibrary(t.Context(), &out, io.Discard, data))
	assert.Regexp(t, `^4 tracks in \S+: 4 added, 0 updated, 0 removed, 1 failed\n`, out.String())
}

// TestScanWithInstance covers local scan while gofi runs. The running gofi scans, and the command
// prints the summary of what it found as without an instance. A refusal of the running gofi reads
// as its own message after the command's name.
func TestScanWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	scanner := scanmocks.NewMockLibraryScanner(t)
	scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, progress func(found, total int)) (source.ScanResult, error) {
			progress(1, 2)

			return source.ScanResult{
				Errors: []error{errors.New("read /music/broken.flac: bad header")}, Missing: []string{"/gone"},
				Added: 2, Updated: 0, Removed: 1, Unchanged: 3, Failed: 1,
			}, nil
		}).Once()
	scanner.EXPECT().ScanLibrary(mock.Anything, mock.Anything).Return(source.ScanResult{}, errNoFolders).Once()

	ipctest.ServeScan(t, data, scanner)

	var out bytes.Buffer

	require.NoError(t, scanLibrary(t.Context(), &out, io.Discard, data))
	assert.Regexp(t, `^5 tracks in \S+: 2 added, 0 updated, 1 removed, 1 failed\n`+
		`not found, tracks kept: /gone\nerror: read /music/broken.flac: bad header\n$`, out.String())

	err := scanLibrary(t.Context(), &out, io.Discard, data)
	require.EqualError(t, err, "local scan: "+errNoFolders.Error())

	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code, "the refusal crosses the socket as one")
}

// errNoFolders is the scanner's refusal of a scan with no music folder.
var errNoFolders = refusal.New("no music folders, set local.paths with gofi config set")

// TestPrintResult covers the summary, missing folder, error, and overflow lines.
func TestPrintResult(t *testing.T) {
	t.Parallel()

	// tests lists scan results and the summary lines written for each after two milliseconds.
	tests := []struct {
		name string
		res  source.ScanResult
		want string
	}{
		{
			name: "counts only",
			res:  source.ScanResult{Added: 1, Updated: 2, Unchanged: 3, Removed: 4},
			want: "6 tracks in 2ms: 1 added, 2 updated, 4 removed, 0 failed\n",
		},
		{
			name: "missing and errors",
			res: source.ScanResult{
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

// TestProgressPrinter covers these cases:
//   - a scan's progress printed at most once a second and not in the first one.
//   - a count that files added since the scan started pass.
//   - a failed write ignored.
func TestProgressPrinter(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder

		progress := newProgressPrinter(&out, time.Now())

		progress.report(1, 10)
		assert.Empty(t, out.String(), "a quick scan prints only its summary")

		time.Sleep(progressEvery)
		progress.report(4, 10)
		progress.report(5, 10)
		assert.Equal(t, "Scanning 4 of 10 files\n", out.String())

		time.Sleep(progressEvery)
		progress.report(12, 10)
		assert.Equal(t, "Scanning 4 of 10 files\nScanning 12 of 12 files\n", out.String())

		failing := newProgressPrinter(failWriter{}, time.Now().Add(-progressEvery))
		failing.report(1, 1)
	})
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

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

// openSession opens a session on a fresh data directory and closes it when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	return sess
}

// copyFixture copies the library fixture into a temporary folder and returns its path.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the folder.
func copyFixture(t *testing.T) string {
	t.Helper()

	dst := filepath.Join(t.TempDir(), "music")
	require.NoError(t, os.CopyFS(dst, os.DirFS(fixtureDir)))

	return dst
}

// scanSession scans the music folders of a session without showing the progress.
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

	return scanWith(t.Context(), out, sessionIndexer(t.Context(), sess), newProgressPrinter(io.Discard, start), start)
}

// setPaths stores paths as local.paths.
//
// Parameters:
//   - t: the test.
//   - sess: the session.
//   - paths: the music folders.
func setPaths(t *testing.T, sess *session.Session, paths ...string) {
	t.Helper()

	_, err := sess.Settings.Set(t.Context(), "local.paths", paths)
	require.NoError(t, err)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// gofi runs the root command with args against a data directory.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - args: the command line after the data directory flag.
//
// Returns:
//   - string: what the command wrote.
//   - error: the command's failure.
func gofi(t *testing.T, data string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := cmd.NewRootCmd(accounts.Connector{})
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// TestScrobbleCommands covers the scrobble commands without the OS keyring: status of a fresh
// data directory, which creates no database, a logout of a service gofi does not know, and logins that fail closed
// because the secrets file the settings name does not exist, before anything is asked. No
// credential ever comes from the command line.
func TestScrobbleCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "scrobble", "status")
	require.NoError(t, err)
	assert.Equal(t, "listenbrainz  not linked                 on  0 queued\n"+
		"lastfm        not linked                 on  0 queued\n"+
		"servers       each server's own sign-in  on  0 queued\n", out)
	assert.NoFileExists(t, filepath.Join(data, "gofi.db"), "the status creates no database")

	_, err = gofi(t, data, "scrobble", "logout", "spotify")
	require.ErrorIs(t, err, scrobble.ErrUnknownService)

	_, err = gofi(t, data, "scrobble", "logout")
	require.Error(t, err, "logout names the service")

	_, err = gofi(t, data, "config", "set", "secrets.backend", "file")
	require.NoError(t, err)

	for _, args := range [][]string{
		{"scrobble", "listenbrainz", "login"}, {"scrobble", "lastfm", "login"}, {"scrobble", "logout", "lastfm"},
	} {
		_, err = gofi(t, data, args...)
		require.ErrorIs(t, err, secrets.ErrNoFile, "%v", args)
	}

	_, err = gofi(t, data, "scrobble", "listenbrainz", "login", "token")
	require.Error(t, err, "a token is never an argument")
}

// TestScrobbleStatusWhileRunning covers scrobble status while gofi runs, which holds the instance
// lock: the status reads the settings the running gofi keeps, alongside it.
func TestScrobbleStatusWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	running := ipctest.Serve(t, data, ipcmocks.NewMockKeeper(t))

	_, err := running.Settings.Set(t.Context(), "scrobble.lastfm", []string{"false"})
	require.NoError(t, err)

	out, err := gofi(t, data, "scrobble", "status")
	require.NoError(t, err)
	assert.Equal(t, "listenbrainz  not linked                 on   0 queued\n"+
		"lastfm        not linked                 off  0 queued\n"+
		"servers       each server's own sign-in  on   0 queued\n", out)
}

// TestScrobbleStatusOutdated covers scrobble status on a database an older gofi wrote, with no
// gofi running: the status migrates the database under the instance lock, backing the old schema
// up, and reads it.
func TestScrobbleStatusOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	out, err := gofi(t, data, "scrobble", "status")
	require.NoError(t, err)
	assert.Equal(t, "listenbrainz  not linked                 on  0 queued\n"+
		"lastfm        not linked                 on  0 queued\n"+
		"servers       each server's own sign-in  on  0 queued\n", out)
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")
}

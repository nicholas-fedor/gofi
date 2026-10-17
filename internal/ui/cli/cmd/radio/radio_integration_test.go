// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/radiocli"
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

// TestRadioCommands covers adding with a genre and a country, importing, listing and removing
// stations, with names of several words, and playing one when gofi is not running.
func TestRadioCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "radio", "add", "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		"--genre", "Ambient / downtempo", "--country", "us")
	require.NoError(t, err)
	assert.Equal(t, "Added Groove Salad.\n", out)

	_, err = gofi(t, data, "radio", "add", "Bad", "https://radio.example/bad", "--country", "USA")
	require.ErrorIs(t, err, stations.ErrBadCountry)

	playlist := filepath.Join(t.TempDir(), "radio.pls")
	require.NoError(t, os.WriteFile(playlist,
		[]byte("[playlist]\nFile1=https://ice.somafm.com/dronezone-128-mp3\nTitle1=Drone Zone\n"), 0o600))

	_, err = gofi(t, data, "radio", "import", playlist)
	require.NoError(t, err)

	out, err = gofi(t, data, "radio", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Drone Zone")
	assert.Regexp(t, `Groove Salad +Ambient / downtempo +US +https://ice\.somafm\.com/groovesalad-128-mp3`, out)
	assert.NotContains(t, out, "Bad", "a refused station is not added")

	_, err = gofi(t, data, "radio", "remove", "Drone", "Zone")
	require.NoError(t, err)

	_, err = gofi(t, data, "radio", "remove", "Drone", "Zone")
	require.ErrorIs(t, err, stations.ErrNoStation)

	_, err = gofi(t, data, "radio", "play", "Groove", "Salad")
	require.ErrorIs(t, err, ipc.ErrNotRunning)
}

// TestRadioBrowserRefusals covers what radio search, browse and add --from-browser refuse before
// they ask radio-browser.info anything: a sort and limits they do not take, a list the directory
// does not keep, the arguments of each form of add, and a short ID no search names.
func TestRadioBrowserRefusals(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	tests := map[string]struct {
		// args is the command line after radio.
		args []string
		// want is the failure, or nil for a usage error of cobra's own.
		want error
	}{
		"bad order":       {args: []string{"search", "jazz", "--order", "random"}, want: radiocli.ErrBadOrder},
		"no limit":        {args: []string{"search", "--limit", "0"}, want: radiocli.ErrBadLimit},
		"bad browse":      {args: []string{"browse", "genres"}, want: nil},
		"browse two":      {args: []string{"browse", "tags", "countries"}, want: nil},
		"negative limit":  {args: []string{"browse", "tags", "--limit", "-1"}, want: radiocli.ErrBadLimit},
		"pick with a url": {args: []string{"add", "--from-browser", "56f6bfc1", "FIP", "https://fip.example"}, want: nil},
		"add without url": {args: []string{"add", "FIP"}, want: nil},
		"unknown id":      {args: []string{"add", "--from-browser", "56f6bfc1"}, want: radiocli.ErrUnknownID},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := gofi(t, data, append([]string{"radio"}, tc.args...)...)
			require.Error(t, err)

			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
			}
		})
	}

	out, err := gofi(t, data, "radio", "list")
	require.NoError(t, err)
	assert.Equal(t, "No stations yet. Add one with gofi radio add.\n", out, "nothing refused is added")
}

// TestRadioListReads covers radio list reading without the instance lock: a fresh data directory
// lists no stations and keeps no database, and while gofi runs, which holds the lock, the list
// shows the station the running gofi keeps.
func TestRadioListReads(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "radio", "list")
	require.NoError(t, err)
	assert.Equal(t, "No stations yet. Add one with gofi radio add.\n", out)
	assert.NoFileExists(t, filepath.Join(data, "gofi.db"), "the list creates no database")

	running := ipctest.Serve(t, data, ipcmocks.NewMockKeeper(t))

	_, err = stations.Add(t.Context(), running.Store, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	out, err = gofi(t, data, "radio", "list")
	require.NoError(t, err, "the list reads alongside the running gofi")
	assert.Contains(t, out, "Groove Salad")
}

// TestRadioListOutdated covers radio list on a database an older gofi wrote, with no gofi
// running: the list migrates the database under the instance lock, backing the old schema up,
// and reads it.
func TestRadioListOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	out, err := gofi(t, data, "radio", "list")
	require.NoError(t, err)
	assert.Equal(t, "No stations yet. Add one with gofi radio add.\n", out)
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")
}

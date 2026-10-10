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

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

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

	root := cmd.NewRootCmd()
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

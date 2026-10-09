// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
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

// TestSourceCommands covers listing no sources, naming one that does not exist, adding one
// without a user, and asking for a sync, which only shows the help, since no such command
// exists. None of them reach a server or the OS keyring.
func TestSourceCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "remove", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "add", "subsonic", "home", "https://music.example")
	require.ErrorIs(t, err, sourcecli.ErrNoUser)

	_, err = gofi(t, data, "source", "add", "jellyfin", "Local", "https://jellyfin.example", "--user", "nick")
	require.ErrorIs(t, err, accounts.ErrReservedName)

	out, err = gofi(t, data, "source", "sync")
	require.NoError(t, err, "a parent command answers an unknown subcommand with its help")
	assert.Contains(t, out, "remove")
	assert.Contains(t, out, "search")
	assert.NotContains(t, out, "sync")
}

// TestSourceSearchCommand covers source search taking the music folders out of search and back
// in, which the setting shows, refusing an unknown source and a value other than on or off, and
// needing both arguments. None of them reach a server or the OS keyring.
func TestSourceSearchCommand(t *testing.T) {
	t.Parallel()

	// tests lists each command line after source search, in order on one data directory, with
	// what it writes or the error it wraps, and the search.local setting it leaves.
	tests := []struct {
		// wantErr is the error the command wraps, or nil.
		wantErr error
		// name names the case.
		name string
		// want is what the command writes.
		want string
		// setting is the search.local setting afterwards.
		setting string
		// args are the arguments after source search.
		args []string
		// fails is whether the command fails, for errors with no sentinel.
		fails bool
	}{
		{name: "local off", args: []string{"local", "off"}, want: "local: not in search\n", setting: "false"},
		{name: "local on", args: []string{"Local", "ON"}, want: "local: in search\n", setting: "true"},
		{name: "unknown source", args: []string{"plex", "off"}, wantErr: accounts.ErrNoAccount, setting: "true"},
		{name: "bad value", args: []string{"local", "maybe"}, wantErr: sourcecli.ErrNotOnOff, setting: "true"},
		{name: "missing value", args: []string{"local"}, fails: true, setting: "true"},
	}

	data := t.TempDir()

	for _, tt := range tests {
		out, err := gofi(t, data, append([]string{"source", "search"}, tt.args...)...)

		switch {
		case tt.wantErr != nil:
			require.ErrorIs(t, err, tt.wantErr, tt.name)
		case tt.fails:
			require.Error(t, err, tt.name)
		default:
			require.NoError(t, err, tt.name)
			assert.Equal(t, tt.want, out, tt.name)
		}

		setting, err := gofi(t, data, "config", "get", "search.local")
		require.NoError(t, err, tt.name)
		assert.Equal(t, tt.setting+"\n", setting, tt.name)
	}
}

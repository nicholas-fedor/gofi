// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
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

// TestSourceCommandsWhileRunning covers the source commands while gofi runs, which holds the
// instance lock: source search goes through the running gofi, while source add and source
// remove, which handle credentials that never cross its socket, are refused with a plain error
// that points to its Sources view, before anything asks for a password.
func TestSourceCommandsWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().SetInSearch(mock.Anything, "local", false).Return("local", nil).Once()

	ipctest.Serve(t, data, keeper)

	out, err := gofi(t, data, "source", "search", "local", "off")
	require.NoError(t, err)
	assert.Equal(t, "local: not in search\n", out)

	// tests lists each command line that handles credentials with the refusal it gets.
	tests := []struct {
		// want is the refusal.
		want error
		// args is the command line.
		args []string
	}{
		{
			want: sourcecli.ErrAddWhileRunning,
			args: []string{"add", "subsonic", "home", "https://music.example", "--user", "nick"},
		},
		{
			want: sourcecli.ErrAddWhileRunning,
			args: []string{"add", "jellyfin", "den", "https://jellyfin.example", "--quick-connect"},
		},
		{want: sourcecli.ErrAddWhileRunning, args: []string{"add", "plex", "den"}},
		{want: sourcecli.ErrRemoveWhileRunning, args: []string{"remove", "home"}},
	}

	for _, tt := range tests {
		_, err = gofi(t, data, append([]string{"source"}, tt.args...)...)
		require.ErrorIs(t, err, tt.want, strings.Join(tt.args, " "))
		assert.Equal(t, tt.want.Error(), err.Error(), "the refusal is the whole message")
	}
}

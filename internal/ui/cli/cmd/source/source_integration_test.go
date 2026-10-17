// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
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

// TestSourceCommands covers listing no sources, naming one that does not exist, adding one
// without a user, and asking for a sync, which only shows the help, since no such command
// exists. The list and the test only read, so they create no database in a fresh data
// directory. None of them reach a server or the OS keyring.
func TestSourceCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	assert.NoFileExists(t, filepath.Join(data, "gofi.db"), "the reads create no database")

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
// instance lock: source search goes through the running gofi, source list and source test read
// the database alongside it, and source test opens the secrets store itself, as credentials never
// cross the socket, while source add and source remove, which change credentials, are refused
// with a plain error that points to its Sources view, before anything asks for a password, and
// so is source edit.
func TestSourceCommandsWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().SetInSearch(mock.Anything, "local", false).Return("local", nil).Once()

	running := ipctest.Serve(t, data, keeper)

	out, err := gofi(t, data, "source", "search", "local", "off")
	require.NoError(t, err)
	assert.Equal(t, "local: not in search\n", out)

	// The running gofi keeps credentials in a secrets file that does not exist, so source test
	// stops at opening it and asks for nothing.
	_, err = running.Settings.Set(t.Context(), "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	acct := accounts.Account{
		Kind: sourcecli.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true,
	}
	_, err = accounts.Add(t.Context(), running.Store, secretstest.NewMemory(), &acct,
		map[string]secrets.Secret{"apikey": secrets.New("k")})
	require.NoError(t, err)

	out, err = gofi(t, data, "source", "list")
	require.NoError(t, err, "the list reads alongside the running gofi")
	assert.Equal(t, "home  subsonic  https://music.example  nick\n", out)

	_, err = gofi(t, data, "source", "test", "nope")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, secrets.ErrNoFile, "the test reads the source and opens the secrets store")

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
		{want: sourcecli.ErrAddYouTubeWhileRunning, args: []string{"add", "youtube"}},
		{want: sourcecli.ErrRemoveWhileRunning, args: []string{"remove", "home"}},
		{want: sourcecli.ErrEditWhileRunning, args: []string{"edit", "home", "--password"}},
		{want: sourcecli.ErrEditWhileRunning, args: []string{"edit", "home", "--name", "den"}},
	}

	for _, tt := range tests {
		_, err = gofi(t, data, append([]string{"source"}, tt.args...)...)
		require.ErrorIs(t, err, tt.want, strings.Join(tt.args, " "))
		assert.Equal(t, tt.want.Error(), err.Error(), "the refusal is the whole message")
	}
}

// TestSourceReadsOutdated covers source list and source test on a database an older gofi wrote,
// as after an upgrade before gofi has started once, with no gofi running: the first read migrates
// the database under the instance lock, backing the old schema up, and both read it. While
// something else holds the lock, a read of such a database refuses with the lock's error.
func TestSourceReadsOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")
	assert.Len(t, storetest.Backups(t, path, version), 1, "the migration backs the old schema up")

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount, "the test reads the migrated database")

	locked := t.TempDir()
	storetest.Outdated(t, filepath.Join(locked, "gofi.db"))

	resolved, err := dirs.Resolve(locked)
	require.NoError(t, err)

	lock, err := instance.Acquire(t.Context(), resolved.Lock())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, lock.Release()) })

	_, err = gofi(t, locked, "source", "list")
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	assert.Contains(t, err.Error(), "source: already running")
}

// TestSourceAddYouTubeWithoutYtdlp covers turning YouTube on where yt-dlp is not installed: the
// command says so and records no source. The PATH holds nothing, so no real program runs.
func TestSourceAddYouTubeWithoutYtdlp(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	data := t.TempDir()

	_, err := gofi(t, data, "source", "add", "youtube")
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")
}

// TestSourceAddYouTubeFlags covers the flags that reach a YouTube account: both go together, and a
// browser yt-dlp does not read cookies from is refused before yt-dlp is looked for or the Google
// sign-in starts. Neither records a source.
func TestSourceAddYouTubeFlags(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	_, err := gofi(t, data, "source", "add", "youtube", "--cookies-from-browser", "netscape", "--google")
	require.ErrorIs(t, err, browsers.ErrUnknown, "both flags go together")

	_, err = gofi(t, data, "source", "add", "youtube", "--cookies-from-browser", "netscape")
	require.ErrorIs(t, err, browsers.ErrUnknown)

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")
}

// TestSourceEditCommand covers source edit through the command line: switching a YouTube source
// that keeps no credentials to a Firefox fork's cookies and renaming it, which never reaches the
// secrets store, turning the cookies off, and refusing a way both set and cleared, or with
// --no-account, before the command runs.
func TestSourceEditCommand(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	acct := accounts.Account{Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home, InSearch: true}

	_, err = accounts.Add(t.Context(), sess.Store, nil, &acct, nil)
	require.NoError(t, err)
	require.NoError(t, sess.Close())

	out, err := gofi(t, data, "source", "edit", "YouTube", "--cookies-from-browser", "zen:Work", "--name", "yt")
	require.NoError(t, err)
	assert.Equal(t, "Renamed YouTube to yt.\nUpdated yt (cookies from Zen (Work)).\n", out)

	for _, flags := range [][]string{
		{"--cookies-from-browser", "zen", "--no-account"},
		{"--cookies-from-browser", "zen", "--no-cookies"},
		{"--google", "--no-google"},
		{"--no-google", "--no-account"},
	} {
		_, err = gofi(t, data, append([]string{"source", "edit", "yt"}, flags...)...)
		require.Error(t, err, "%v", flags)
		assert.Contains(t, err.Error(), "none of the others can be", "%v", flags)
	}

	out, err = gofi(t, data, "source", "edit", "yt", "--no-cookies")
	require.NoError(t, err)
	assert.Equal(t, "Updated yt (no account).\n", out)

	_, err = gofi(t, data, "source", "edit", "yt")
	require.ErrorIs(t, err, sourcecli.ErrNothingToEdit)

	out, err = gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "yt  youtube")
}

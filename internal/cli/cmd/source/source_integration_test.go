// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source_test

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	managermocks "github.com/nicholas-fedor/gofi/internal/accounts/manager/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// gofi runs the root command with arguments against a data directory, on a computer with yt-dlp.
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

	return gofiWith(t, ytdlptest.New(t).Runner(), data, args...)
}

// gofiWith runs the root command with arguments against a data directory, with every kind of source.
//
// Parameters:
//   - t: the test.
//   - runner: runs yt-dlp for the YouTube sources.
//   - data: the data directory.
//   - args: the command line after the data directory flag.
//
// Returns:
//   - string: what the command wrote.
//   - error: the command's failure.
func gofiWith(t *testing.T, runner *ytdlp.Runner, data string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := cmd.NewRootCmd(map[string]accounts.Kind{
		accounts.KindSubsonic:   subsonic.Kind{},
		accounts.KindJellyfin:   jellyfin.Kind{Poll: 0, FFmpeg: false},
		accounts.KindPlex:       plex.Kind{TV: "", Poll: 0},
		accounts.KindSoundCloud: soundcloud.Kind{Listen: "", Base: ""},
		accounts.KindYouTube: youtube.Kind{
			Ytdlp: runner, Ends: youtube.Endpoints{YouTube: "", Google: "", LoopbackMedia: false},
		},
	}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// TestSourceCommands covers:
//   - listing no sources.
//   - naming a source that does not exist.
//   - adding one without a user.
//   - asking for a sync, which only shows the help, since no such command exists.
//
// The list and the test only read, so they create no database in a fresh data directory. None of
// them reach a server or the OS keyring.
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
	require.EqualError(t, err, "a user name is needed (pass --user, or --api-key to log in with a key)")

	_, err = gofi(t, data, "source", "add", "jellyfin", "Local", "https://jellyfin.example", "--user", "nick")
	require.ErrorIs(t, err, accounts.ErrReservedName)

	out, err = gofi(t, data, "source", "sync")
	require.NoError(t, err, "a parent command answers an unknown subcommand with its help")
	assert.Contains(t, out, "remove")
	assert.Contains(t, out, "search")
	assert.NotContains(t, out, "sync")
}

// TestSourceSearchCommand covers source search taking the music folders out of search and back in.
//
// The setting shows both. It covers refusing an unknown source and a value other than on or off,
// and needing both arguments. None of them reach a server or the OS keyring.
func TestSourceSearchCommand(t *testing.T) {
	t.Parallel()

	// tests lists each command line after source search, in order on one data directory. Each case
	// gives what it writes or the error it wraps, and the search.local setting it leaves.
	tests := []struct {
		// wantErr is the error the command wraps, or nil.
		wantErr error
		// message is the whole message of a refusal with no sentinel, or "".
		message string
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
		{name: "bad value", args: []string{"local", "maybe"}, message: `the value is on or off: "maybe"`, setting: "true"},
		{name: "missing value", args: []string{"local"}, fails: true, setting: "true"},
	}

	data := t.TempDir()

	for _, tt := range tests {
		out, err := gofi(t, data, append([]string{"source", "search"}, tt.args...)...)

		switch {
		case tt.wantErr != nil:
			require.ErrorIs(t, err, tt.wantErr, tt.name)
		case tt.message != "":
			require.EqualError(t, err, tt.message, tt.name)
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

// TestSourceCommandsWhileRunning covers the source commands while gofi runs and holds the instance
// lock.
//
// Source search goes through the running gofi, and source list and source test read the database
// alongside it. Source add, source edit, and source remove change credentials, so they are refused
// before anything asks for a password, with a plain error that points to its Sources view.
func TestSourceCommandsWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	picker := managermocks.NewMockPicker(t)
	picker.EXPECT().SetInSearch(mock.Anything, "local", false).Return("local", nil).Once()

	running := ipctest.ServeSearch(t, data, picker)

	out, err := gofi(t, data, "source", "search", "local", "off")
	require.NoError(t, err)
	assert.Equal(t, "local: not in search\n", out)

	// The running gofi keeps credentials in a secrets file that does not exist, so source test
	// stops at opening it and asks for nothing.
	_, err = running.Settings.Set(t.Context(), "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	acct := accounts.Account{
		Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true,
	}
	accountstest.Add(t, running.Store, secretstest.NewMemory(), &acct,
		map[string]secrets.Secret{"apikey": secrets.New("k")})

	out, err = gofi(t, data, "source", "list")
	require.NoError(t, err, "the list reads alongside the running gofi")
	assert.Equal(t, "home  subsonic  https://music.example  nick\n", out)

	_, err = gofi(t, data, "source", "test", "nope")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, secrets.ErrNoFile, "the test reads the source and opens the secrets store")

	// tests lists each command line that handles credentials with the refusal it gets.
	tests := []struct {
		// want is the refusal's whole message.
		want string
		// args is the command line.
		args []string
	}{
		{
			want: "already running: add sources from its Sources view, or quit it first",
			args: []string{"add", "subsonic", "home", "https://music.example", "--user", "nick"},
		},
		{
			want: "already running: add sources from its Sources view, or quit it first",
			args: []string{"add", "jellyfin", "den", "https://jellyfin.example", "--quick-connect"},
		},
		{want: "already running: add sources from its Sources view, or quit it first", args: []string{"add", "plex", "den"}},
		{want: "already running: add YouTube from its Sources view, or quit it first", args: []string{"add", "youtube"}},
		{want: "already running: remove sources from its Sources view, or quit it first", args: []string{"remove", "home"}},
		{want: "already running: edit sources from its Sources view, or quit it first", args: []string{"edit", "home", "--password"}},
		{want: "already running: edit sources from its Sources view, or quit it first", args: []string{"edit", "home", "--name", "den"}},
	}

	for _, tt := range tests {
		_, err = gofi(t, data, append([]string{"source"}, tt.args...)...)
		require.EqualError(t, err, tt.want, "the refusal is the whole message: "+strings.Join(tt.args, " "))
	}
}

// TestSourceReadsOutdated covers source list on a database an older gofi wrote.
//
// It runs with no gofi running, and while the older gofi still holds the instance lock after an
// upgrade. In both cases the list refuses and says how to upgrade the database. It does not report
// that gofi runs, and it migrates nothing.
func TestSourceReadsOutdated(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	path := filepath.Join(data, "gofi.db")
	version := storetest.Outdated(t, path)

	_, err := gofi(t, data, "source", "list")
	require.ErrorContains(t, err, "start gofi to upgrade the database")
	assert.Empty(t, storetest.Backups(t, path, version), "a read migrates nothing")

	locked := t.TempDir()
	storetest.Outdated(t, filepath.Join(locked, "gofi.db"))

	resolved, err := dirs.Resolve(locked)
	require.NoError(t, err)

	lock, err := instance.Acquire(t.Context(), resolved.Lock())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, lock.Release()) })

	_, err = gofi(t, locked, "source", "list")
	require.ErrorContains(t, err, "start gofi to upgrade the database")
	require.NotErrorIs(t, err, instance.ErrAlreadyRunning)
}

// TestSourceAddYouTubeWithoutYtdlp covers turning YouTube on where yt-dlp is not installed. Browser
// cookies need it, and the command says so before it records a source. A source without an account needs
// none.
func TestSourceAddYouTubeWithoutYtdlp(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	_, err := gofiWith(t, ytdlptest.Missing(), data, "source", "add", "youtube", "--cookies-from-browser", "firefox")
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	out, err := gofiWith(t, ytdlptest.Missing(), data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")

	out, err = gofiWith(t, ytdlptest.Missing(), data, "source", "add", "youtube")
	require.NoError(t, err)
	assert.Equal(t, "Added YouTube (no account, no yt-dlp). It shows in gofi from its next start.\n", out)
}

// TestSourceAddYouTubeFlags covers the flags that access a YouTube account. Both go together, and a
// browser yt-dlp does not read cookies from is refused, with no source recorded, before yt-dlp is
// looked for or the Google sign-in starts.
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

// TestSourceEditCommand covers source edit through the command line:
//   - switching a YouTube source that keeps no credentials to a Firefox fork's cookies and renaming
//     it, neither of which reaches the secrets store.
//   - turning the cookies off.
//   - refusing a way both set and cleared, or with --no-account, before the command runs.
func TestSourceEditCommand(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	acct := accounts.Account{Kind: accounts.KindYouTube, Name: "YouTube", URL: links.Home, InSearch: true}

	accountstest.Add(t, sess.Store, nil, &acct, nil)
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
	require.EqualError(t, err, "nothing to change: pass --name, or a flag for what the source signs in with")

	out, err = gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "yt  youtube")
}

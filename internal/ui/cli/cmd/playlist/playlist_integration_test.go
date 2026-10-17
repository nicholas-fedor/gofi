// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/playlistcli"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// gofi runs the root command with args against a data directory, with no terminal on its
// input.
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

// localFiles writes files named by names in a temporary directory and returns a queue item for
// each.
//
// Parameters:
//   - t: the test.
//   - names: the files' titles.
//
// Returns:
//   - []playback.Item: the items, in order.
func localFiles(t *testing.T, names ...string) []playback.Item {
	t.Helper()

	dir := t.TempDir()
	items := make([]playback.Item, 0, len(names))

	for _, name := range names {
		path := filepath.Join(dir, name+".flac")
		require.NoError(t, os.WriteFile(path, []byte("fLaC"), 0o600))
		items = append(items, playback.Item{Source: "local", Ref: path, Title: name})
	}

	return items
}

// TestPlaylistCommands covers the playlist commands without a running gofi: creating a playlist
// whose name joins its words, adding the saved queue, listing and showing it, moving and
// removing entries, renaming, deleting, which needs --yes without a terminal, and playing, which
// needs a running gofi.
func TestPlaylistCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	items := localFiles(t, "Angel", "Teardrop", "Dissolved Girl")

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	require.NoError(t, resume.Save(t.Context(), sess.Store, &playback.Saved{
		Items: items, Order: []int{0, 1, 2}, Current: 0, Volume: 1, Repeat: playback.RepeatOff,
	}))
	require.NoError(t, sess.Close())

	steps := []struct {
		// args is the command line.
		args []string
		// want is what the command writes.
		want string
	}{
		{args: []string{"playlist", "create", "Road", "Trip"}, want: "Created Road Trip.\n"},
		{
			args: []string{"playlist", "add", "road", "trip", "--queue"},
			want: "Added 3 tracks to Road Trip. It holds 3 tracks.\n",
		},
		{args: []string{"playlist", "move", "Road", "Trip", "3", "1"}, want: "Moved entry 3 of Road Trip to 1.\n"},
		{
			args: []string{"playlist", "remove", "Road", "Trip", "2"},
			want: "Removed 1 entry from Road Trip. It holds 2 tracks.\n",
		},
		{args: []string{"playlist", "show", "Road", "Trip"}, want: "Road Trip: 2 tracks, -\n" +
			"1  Dissolved Girl      -\n2  Teardrop            -\n"},
		{args: []string{"playlist", "rename", "Road Trip", "Night Drive"}, want: "Renamed Road Trip to Night Drive.\n"},
	}

	for _, step := range steps {
		out, stepErr := gofi(t, data, step.args...)
		require.NoError(t, stepErr, "%v", step.args)
		assert.Equal(t, step.want, out, "%v", step.args)
	}

	out, err := gofi(t, data, "playlist", "list")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out, "Night Drive  2 tracks  -  updated "), out)

	_, err = gofi(t, data, "playlist", "play", "Night", "Drive")
	require.ErrorIs(t, err, ipc.ErrNotRunning)

	_, err = gofi(t, data, "playlist", "delete", "Night", "Drive")
	require.ErrorIs(t, err, playlistcli.ErrNeedsYes)

	out, err = gofi(t, data, "playlist", "delete", "Night", "Drive", "--yes")
	require.NoError(t, err)
	assert.Equal(t, "Deleted Night Drive.\n", out)

	out, err = gofi(t, data, "playlist", "list")
	require.NoError(t, err)
	assert.Equal(t, "No playlists yet. Create one with gofi playlist create.\n", out)
}

// TestPlaylistArgs covers the command lines the playlist commands refuse: add with neither or
// both of --current and --queue, remove without a position, and move with a position that is not
// a number.
func TestPlaylistArgs(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	for _, args := range [][]string{
		{"playlist", "add", "Mix"},
		{"playlist", "add", "Mix", "--current", "--queue"},
		{"playlist", "remove", "Mix", "Tape"},
		{"playlist", "move", "Mix", "one", "2"},
		{"playlist", "rename", "Mix"},
	} {
		_, err := gofi(t, data, args...)
		require.Error(t, err, "%v", args)
	}
}

// TestPlaylistCommandsRunning covers the playlist commands while gofi runs: the changes and the
// play go through it, adding its own current item, and queuing the entries as from the playlist, and
// show reads the database alongside it.
func TestPlaylistCommandsRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	items := localFiles(t, "Angel", "Teardrop")
	ctrl := ipcmocks.NewMockController(t)
	ipctest.ServePlaylists(t, data, ipcmocks.NewMockKeeper(t), ctrl)

	ctrl.EXPECT().State(mock.Anything).Return(playback.State{
		Queue: []playback.Entry{{Item: items[0], ID: 1}, {Item: items[1], ID: 2}}, Current: 2,
		Status: playback.StatusPlaying,
	}, nil).Once()

	// The play waits on the snapshots until its entry opens, which the state shows done.
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Once()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Once()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	// The play queues the entry naming the playlist, the first gofi made, as where it came from.
	queued := items[1]
	queued.From = playlists.Origin(1)
	ctrl.EXPECT().Play(mock.Anything, []playback.Item{queued}, 0).Return(nil).Once()

	for _, args := range [][]string{
		{"playlist", "create", "Mix"},
		{"playlist", "add", "Mix", "--current"},
	} {
		_, err := gofi(t, data, args...)
		require.NoError(t, err, "%v", args)
	}

	out, err := gofi(t, data, "playlist", "show", "Mix")
	require.NoError(t, err)
	assert.Equal(t, "Mix: 1 track, -\n1  Teardrop      -\n", out)

	out, err = gofi(t, data, "playlist", "play", "Mix", "--shuffle")
	require.NoError(t, err)
	assert.Equal(t, "Playing Mix, 1 track.\n", out)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite_test

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"testing"
	"time"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/resume/resumetest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// gofi runs the root command with arguments against a data directory, with no terminal on its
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

	root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// angel returns the queue item of a server's song.
//
// Returns:
//   - queue.Item: the item.
func angel() queue.Item {
	return queue.Item{
		Source: "subsonic:3", Ref: "tr-1", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine",
		AlbumRef: "al-1", Year: 1998, Duration: 6*time.Minute + 19*time.Second,
	}
}

// TestFavoriteCommands covers the favorite commands without a running gofi:
//   - marking the saved queue's current track, its album and artist, and a station once.
//   - listing them newest first, of every kind and of one. The server gofi has no account for is
//     marked source removed.
//   - unmarking the track, once.
func TestFavoriteCommands(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	resumetest.Save(t, sess.Store, &queue.Saved{
		Items: []queue.Item{angel()}, Order: []int{0}, Current: 0, Volume: 1, Repeat: queue.RepeatOff,
	})
	_, err = stations.NewLibrary(sess.Store).AddStation(t.Context(), "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)
	require.NoError(t, sess.Close())

	steps := []struct {
		// args is the command line.
		args []string
		// want is what the command writes.
		want string
	}{
		{
			args: []string{"favorite", "add", "--current"},
			want: "Added the track Angel by Massive Attack to your favorites.\n",
		},
		{
			args: []string{"favorite", "add", "-c"},
			want: "The track Angel by Massive Attack is already a favorite.\n",
		},
		{
			args: []string{"favorite", "add", "--current", "--album"},
			want: "Added the album Mezzanine by Massive Attack to your favorites.\n",
		},
		{
			args: []string{"favorite", "add", "--current", "--artist"},
			want: "Added the artist Massive Attack to your favorites.\n",
		},
		{
			args: []string{"favorite", "add", "--station", "Groove Salad"},
			want: "Added the station Groove Salad to your favorites.\n",
		},
		{
			args: []string{"favorite", "list"},
			want: "station  Groove Salad                               -\n" +
				"artist   Massive Attack                             -     source removed\n" +
				"album    Mezzanine       Massive Attack             -     source removed\n" +
				"track    Angel           Massive Attack  Mezzanine  6:19  source removed\n",
		},
		{
			args: []string{"favorite", "list", "--kind", "album"},
			want: "Mezzanine  Massive Attack    -  source removed\n",
		},
		{
			args: []string{"favorite", "remove", "--current"},
			want: "Removed the track Angel by Massive Attack from your favorites.\n",
		},
		{
			args: []string{"favorite", "remove", "--current"},
			want: "The track Angel by Massive Attack is not a favorite.\n",
		},
		{
			args: []string{"favorite", "list", "--kind", "track"},
			want: "No favorite tracks yet. Mark one with gofi favorite add.\n",
		},
	}

	for _, step := range steps {
		out, stepErr := gofi(t, data, step.args...)
		require.NoError(t, stepErr, "%v", step.args)
		assert.Equal(t, step.want, out, "%v", step.args)
	}

	_, err = gofi(t, data, "favorite", "add", "--station", "Drone Zone")
	require.ErrorIs(t, err, stations.ErrNoStation)

	empty := t.TempDir()

	out, err := gofi(t, empty, "favorite", "list")
	require.NoError(t, err)
	assert.Equal(t, "No favorites yet. Mark one with gofi favorite add.\n", out)

	_, err = gofi(t, empty, "favorite", "add", "--current")
	require.ErrorIs(t, err, queue.ErrNothingPlaying)
}

// TestFavoriteArgs covers the command lines the favorite commands refuse:
//   - add with neither or both of --current and --station.
//   - both --album and --artist.
//   - --album with --station.
//   - an empty --station.
//   - an argument.
//   - a kind list does not know.
func TestFavoriteArgs(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	for _, args := range [][]string{
		{"favorite", "add"},
		{"favorite", "add", "--current", "--station", "Groove Salad"},
		{"favorite", "remove", "--current", "--album", "--artist"},
		{"favorite", "add", "Angel", "--current"},
		{"favorite", "list", "--kind", "playlist"},
	} {
		_, err := gofi(t, data, args...)
		require.Error(t, err, "%v", args)
	}

	for _, args := range [][]string{
		{"favorite", "add", "--station", "Groove Salad", "--album"},
		{"favorite", "add", "--station", ""},
	} {
		_, err := gofi(t, data, args...)
		require.ErrorContains(t, err, "--album and --artist go with --current, and --station takes a name", "%v", args)
	}

	_, err := gofi(t, data, "favorite", "list", "--kind", "playlist")
	require.EqualError(t, err, "favorite list: a favorite is a track, an album, an artist or a station: \"playlist\"")
}

// TestFavoriteCommandsRunning covers the favorite commands while gofi runs. Add and remove go
// through it and mark its own current item and a station, and list reads the database alongside it.
func TestFavoriteCommandsRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctrl := remotemocks.NewMockController(t)
	sess := ipctest.ServeFavorites(t, data, ctrl)

	salad, err := stations.NewLibrary(sess.Store).AddStation(t.Context(), "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	ctrl.EXPECT().State(mock.Anything).Return(playback.State{
		Queue: []queue.Entry{{Item: angel(), ID: 4}}, Current: 4, Status: playback.StatusPlaying,
	}, nil).Twice()

	for _, args := range [][]string{
		{"favorite", "add", "--station", "Groove Salad"},
		{"favorite", "add", "--current", "--album"},
		{"favorite", "add", "--current"},
	} {
		_, err = gofi(t, data, args...)
		require.NoError(t, err, "%v", args)
	}

	out, err := gofi(t, data, "favorite", "remove", "--station", "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "Removed the station Groove Salad from your favorites.\n", out)

	out, err = gofi(t, data, "favorite", "list")
	require.NoError(t, err)
	assert.Equal(t, "track  Angel      Massive Attack  Mezzanine  6:19  source removed\n"+
		"album  Mezzanine  Massive Attack             -     source removed\n", out)

	_, err = gofi(t, data, "favorite", "add", "--station", "Drone Zone")

	var wire *ipc.Error
	require.ErrorAs(t, err, &wire)
	assert.Contains(t, wire.Message, "no station with that name")

	ok, err := favorites.NewLibrary(sess.Store, queuetest.Empty, favorites.NewStoreChecker(sess.Store, os.Stat)).Is(t.Context(), []favorites.Key{
		{Source: "radio", Ref: strconv.FormatInt(salad.ID, 10), Kind: favorites.KindStation},
	})
	require.NoError(t, err)
	assert.Empty(t, ok, "the running gofi removed the station")
}

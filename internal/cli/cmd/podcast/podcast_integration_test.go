// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// feed is the fake host's feed: two episodes, newest first. %[1]s becomes the host's address.
const feed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
  <title>Song Exploder</title><itunes:author>Hrishikesh Hirway</itunes:author>
  <item><title>Kerala</title><guid>e2</guid><pubDate>Fri, 09 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>18:30</itunes:duration><enclosure url="%[1]s/2.mp3" type="audio/mpeg"/></item>
  <item><title>Hyperballad</title><guid>e1</guid><pubDate>Fri, 02 Oct 2026 07:00:00 GMT</pubDate>
    <itunes:duration>1:02:03</itunes:duration><enclosure url="%[1]s/1.mp3" type="audio/mpeg"/></item>
</channel></rss>`

// gofi runs the root command with arguments against a data directory.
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

// The values that the tests of private feeds use.
const (
	// privateToken is the token of the private feed addresses.
	privateToken = "tok-6a2f0e9b14"
	// privateArg is the refusal of a private feed address as an argument.
	privateArg = "private feed: add it with gofi podcast add -, which asks for its URL"
)

// newHost starts a fake podcast host whose feed is at /feed.xml, sent with an entity tag so a
// refresh downloads it only when it changed. The test closes it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the feed's address.
func newHost(t *testing.T) string {
	t.Helper()

	var server *httptest.Server

	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed.xml" {
			http.NotFound(w, r)

			return
		}

		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)

			return
		}

		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprintf(w, feed, server.URL)
	}))
	t.Cleanup(server.Close)

	return server.URL + "/feed.xml"
}

// TestPodcastAddRefusesPrivate covers a private feed's URL on the command line, with gofi running
// or not. It covers one with a token in its query string or user info, and one given with
// --private. Each is refused naming podcast add -, without repeating the URL. The refusal comes
// before any secrets store or database opens.
func TestPodcastAddRefusesPrivate(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	address := newHost(t)

	for _, args := range [][]string{
		{"podcast", "add", address + "?token=" + privateToken},
		{"podcast", "add", strings.Replace(address, "http://", "http://member:"+privateToken+"@", 1)},
		{"podcast", "add", address, "--private"},
	} {
		_, err := gofi(t, data, args...)
		require.ErrorContains(t, err, privateArg, "%+v", args)
		assert.NotContains(t, err.Error(), privateToken, "%+v", args)
	}

	_, err := os.Stat(filepath.Join(data, "gofi.db"))
	require.ErrorIs(t, err, os.ErrNotExist, "no database opened")
}

// TestPodcastCommands covers the podcast commands without a running gofi:
//   - adding a feed, which cannot be added twice.
//   - listing it and listing its episodes.
//   - refreshing it when it has not changed.
//   - exporting the list readable by the owner only.
//   - removing it and importing the list back.
//   - playing, which needs a running gofi.
func TestPodcastCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	address := newHost(t)

	out, err := gofi(t, data, "podcast", "add", address)
	require.NoError(t, err)
	assert.Equal(t, "Added Song Exploder, 2 episodes.\n", out)

	_, err = gofi(t, data, "podcast", "add", address)
	require.ErrorIs(t, err, podcasts.ErrExists)

	out, err = gofi(t, data, "podcast", "list")
	require.NoError(t, err)
	assert.Regexp(t, `^Song Exploder +Hrishikesh Hirway +2 episodes +http://127\.0\.0\.1:\d+/feed\.xml\n$`, out)

	out, err = gofi(t, data, "podcast", "episodes", "song", "exploder", "--limit", "1")
	require.NoError(t, err)
	assert.Regexp(t, `^1 +2026-10-09 +18:30 +new +Kerala\n$`, out)

	out, err = gofi(t, data, "podcast", "refresh")
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder: up to date\n", out)

	list := filepath.Join(t.TempDir(), "podcasts.opml")

	out, err = gofi(t, data, "podcast", "export", list)
	require.NoError(t, err)
	assert.Equal(t, "Exported 1 podcasts to "+list+".\n", out)

	info, err := os.Stat(list)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the list is readable by the owner only")

	out, err = gofi(t, data, "podcast", "remove", "Song", "Exploder")
	require.NoError(t, err)
	assert.Equal(t, "Removed Song Exploder.\n", out)

	_, err = gofi(t, data, "podcast", "remove", "Song", "Exploder")
	require.ErrorIs(t, err, podcasts.ErrNoPodcast)

	out, err = gofi(t, data, "podcast", "import", list)
	require.NoError(t, err)
	assert.Equal(t, "Added 1 podcasts, skipped 0 already added.\n", out)

	_, err = gofi(t, data, "podcast", "play", "Song", "Exploder")
	require.ErrorIs(t, err, ipc.ErrNotRunning)
}

// TestPodcastCommandsWhileRunning covers the podcast commands while gofi runs. Adding,
// refreshing and removing go through the running gofi, which fetches the feed and stores it in
// its own database. The episodes list reads alongside it. Playing replaces its queue with the
// episode and resumes it where it stopped. The name play takes is every word given, as the other
// commands take theirs. The --episode flag takes the episode's number.
func TestPodcastCommandsWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	address := newHost(t)
	ctrl := remotemocks.NewMockController(t)
	running := ipctest.ServePodcasts(t, data, ctrl, httpx.NewClient())

	out, err := gofi(t, data, "podcast", "add", address)
	require.NoError(t, err)
	assert.Equal(t, "Added Song Exploder, 2 episodes.\n", out)

	found, err := podcasts.Find(t.Context(), running.Store, "Song Exploder")
	require.NoError(t, err, "the running gofi added it")

	episodes, err := podcasts.Episodes(t.Context(), running.Store, found.ID, 0)
	require.NoError(t, err)
	require.Len(t, episodes, 2)
	require.NoError(t, podcasts.SetPosition(t.Context(), running.Store, episodes[0].ID, 95*time.Second))

	out, err = gofi(t, data, "podcast", "episodes", "Song Exploder")
	require.NoError(t, err)
	assert.Regexp(t, `1 +2026-10-09 +18:30 +at 1:35 +Kerala\n2 +2026-10-02 +1:02:03 +new +Hyperballad\n`, out)

	// Each play waits on the snapshots until its episode opens, which the state shows done. The
	// controller opens the first episode where it stopped, with no seek after the open.
	resumed := ipctest.Played(t, running.Store, found.Title, "1")

	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Times(3)
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{
		Queue: []queue.Entry{{Item: resumed, ID: 1}}, Current: 1, Position: 95 * time.Second,
		Status: playback.StatusPlaying,
	}, nil).Once()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Twice()
	ctrl.EXPECT().Play(mock.Anything, []queue.Item{resumed}, 0).Return(nil).Once()

	out, err = gofi(t, data, "podcast", "play", "Song", "Exploder")
	require.NoError(t, err)
	assert.Equal(t, "Playing Kerala from Song Exploder at 1:35.\n", out)

	ctrl.EXPECT().Play(mock.Anything, []queue.Item{ipctest.Played(t, running.Store, found.Title, "2")}, 0).
		Return(nil).Twice()

	out, err = gofi(t, data, "podcast", "play", "Song", "Exploder", "--episode", "2")
	require.NoError(t, err)
	assert.Equal(t, "Playing Hyperballad from Song Exploder.\n", out)

	out, err = gofi(t, data, "podcast", "play", "song exploder", "-e", "Hyperballad")
	require.NoError(t, err)
	assert.Equal(t, "Playing Hyperballad from Song Exploder.\n", out)

	_, err = gofi(t, data, "podcast", "add", address+"?token="+privateToken)
	require.ErrorContains(t, err, privateArg, "a private URL is refused before it could reach the socket")

	_, err = gofi(t, data, "podcast", "play", "Nothing")
	require.ErrorContains(t, err, "no podcast matches")

	out, err = gofi(t, data, "podcast", "refresh", "Song")
	require.NoError(t, err)
	assert.Equal(t, "Song Exploder: up to date\n", out)

	out, err = gofi(t, data, "podcast", "remove", "Song Exploder")
	require.NoError(t, err)
	assert.Equal(t, "Removed Song Exploder.\n", out)

	all, err := podcasts.List(t.Context(), running.Store)
	require.NoError(t, err)
	assert.Empty(t, all, "the running gofi removed it")
}

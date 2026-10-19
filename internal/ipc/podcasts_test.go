// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// servePodcastsOnPipe runs a server with the podcast methods for one in-memory connection and
// returns the client end, with a mock controller and a mock podcast keeper. The server stops
// when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - net.Conn: the client end of the connection.
//   - *mocks.MockController: the controller mock.
//   - *mocks.MockPodcastKeeper: the podcast keeper mock.
func servePodcastsOnPipe(t *testing.T) (net.Conn, *mocks.MockController, *mocks.MockPodcastKeeper) {
	t.Helper()

	ctrl, keeper := mocks.NewMockController(t), mocks.NewMockPodcastKeeper(t)
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: ctrl, Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: keeper, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	ctx, cancel := context.WithCancel(t.Context())
	server, client := net.Pipe()

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		wg.Wait()
	})

	return client, ctrl, keeper
}

// newPodcastClient returns a greeted client of a server with the podcast methods.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the client.
//   - *mocks.MockController: the controller mock.
//   - *mocks.MockPodcastKeeper: the podcast keeper mock.
func newPodcastClient(t *testing.T) (*Client, *mocks.MockController, *mocks.MockPodcastKeeper) {
	t.Helper()

	conn, ctrl, keeper := servePodcastsOnPipe(t)

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	return client, ctrl, keeper
}

// playError plays an episode through client and returns only the failure.
//
// Parameters:
//   - ctx: bounds the call.
//   - client: the client.
//   - name: the podcast.
//   - episode: the episode, or "".
//
// Returns:
//   - error: the call failure.
func playError(ctx context.Context, client *Client, name, episode string) error {
	_, _, _, err := client.PlayPodcast(ctx, name, episode) //nolint:dogsled // Only the failure matters here.

	return err
}

// expectOpenedAt makes the next play's open end in a state that shows item playing at position.
//
// Parameters:
//   - ctrl: the controller mock.
//   - item: the item playing.
//   - position: where it plays.
func expectOpenedAt(ctrl *mocks.MockController, item *playback.Item, position time.Duration) {
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Once()

	ctrl.EXPECT().State(mock.Anything).Return(playback.State{
		Queue: []playback.Entry{{Item: *item, ID: 1}}, Current: 1, Position: position, Status: playback.StatusPlaying,
	}, nil).Once()
}

// TestPlayPodcast covers podcast.play: the episode the keeper picks replaces the queue as an
// item that names it by its ID, and an episode stopped partway opens there, with no seek after
// the open, and reports where it opened.
func TestPlayPodcast(t *testing.T) {
	t.Parallel()

	client, ctrl, keeper := newPodcastClient(t)
	podcast := podcasts.Podcast{ID: 3, Title: "Song Exploder", Author: "Hrishikesh Hirway"}
	episode := podcasts.Episode{ID: 17, Title: "Kerala", Position: 95 * time.Second, Duration: time.Hour}
	item := podcasts.Item(&podcast, &episode)

	keeper.EXPECT().Pick(mock.Anything, "exploder", "2").Return(podcast, episode, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, []playback.Item{item}, 0).Return(nil).Once()
	expectOpenedAt(ctrl, &item, 95*time.Second)

	title, show, resumed, err := client.PlayPodcast(t.Context(), "exploder", "2")
	require.NoError(t, err)
	assert.Equal(t, "Kerala", title)
	assert.Equal(t, "Song Exploder", show)
	assert.Equal(t, 95*time.Second, resumed)
}

// TestPlayPodcastFromStart covers the episodes that play from their start, which report no
// resume: one never started, one finished, one whose file cannot start partway through, and one
// another command replaced before it opened.
func TestPlayPodcastFromStart(t *testing.T) {
	t.Parallel()

	podcast := podcasts.Podcast{ID: 3, Title: "Song Exploder"}
	other := playback.Item{Source: "local", Ref: "/music/a.flac", Title: "Angel"}

	// tests lists each episode with the item and the position its open ends at.
	tests := []struct {
		episode  podcasts.Episode
		playing  *playback.Item
		name     string
		position time.Duration
	}{
		{name: "never started", episode: podcasts.Episode{ID: 1, Title: "Fresh"}, position: 3 * time.Millisecond},
		{
			name: "finished", episode: podcasts.Episode{ID: 2, Title: "Done", Position: time.Minute, Finished: true},
			position: 0,
		},
		{name: "cannot start partway", episode: podcasts.Episode{ID: 4, Title: "M4A", Position: time.Minute}, position: 0},
		{
			name: "replaced", episode: podcasts.Episode{ID: 5, Title: "Gone", Position: time.Minute}, playing: &other,
			position: 2 * time.Minute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, ctrl, keeper := newPodcastClient(t)
			item := podcasts.Item(&podcast, &tt.episode)

			playing := &item
			if tt.playing != nil {
				playing = tt.playing
			}

			keeper.EXPECT().Pick(mock.Anything, "song", "").Return(podcast, tt.episode, nil).Once()
			ctrl.EXPECT().Play(mock.Anything, []playback.Item{item}, 0).Return(nil).Once()
			expectOpenedAt(ctrl, playing, tt.position)

			_, _, resumed, err := client.PlayPodcast(t.Context(), "song", "")
			require.NoError(t, err)
			assert.Zero(t, resumed)
		})
	}
}

// TestPlayPodcastFails covers a play that fails: a name nothing matches is the client's mistake,
// and the controller's failures are the instance's.
func TestPlayPodcastFails(t *testing.T) {
	t.Parallel()

	client, ctrl, keeper := newPodcastClient(t)
	podcast := podcasts.Podcast{ID: 3, Title: "Song Exploder"}
	episode := podcasts.Episode{ID: 1, Title: "Kerala", Position: time.Minute}

	keeper.EXPECT().Pick(mock.Anything, "nope", "").Return(podcasts.Podcast{}, podcasts.Episode{},
		fmt.Errorf("%w: nope", podcasts.ErrNoPodcast)).Once()
	keeper.EXPECT().Pick(mock.Anything, "song", "").Return(podcast, episode, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errRefused).Once()
	expectOpened(ctrl, 1, 0)

	err := playError(t.Context(), client, "nope", "")
	assert.Equal(t, &Error{Message: "no podcast matches: nope", Code: CodeInvalidParams}, err)

	err = playError(t.Context(), client, "song", "")
	assert.Equal(t, &Error{Message: "play: refused", Code: CodeFailed}, err)
}

// TestPodcastsInvalidParams covers podcast requests whose params do not decode, which the server
// refuses without reaching the keeper, and a server without the podcast methods.
func TestPodcastsInvalidParams(t *testing.T) {
	t.Parallel()

	conn, _, _ := servePodcastsOnPipe(t)

	replies := exchange(t, conn,
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`,
		`{"jsonrpc":"2.0","id":2,"method":"podcast.add","params":{"url":1}}`,
		`{"jsonrpc":"2.0","id":3,"method":"podcast.import","params":{"feeds":"x"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"podcast.refresh","params":[]}`,
		`{"jsonrpc":"2.0","id":5,"method":"podcast.remove","params":{"name":false}}`,
		`{"jsonrpc":"2.0","id":6,"method":"podcast.play","params":{"episode":2}}`,
	)

	require.Len(t, replies, 6)

	for _, reply := range replies[1:] {
		assert.Contains(t, reply, `"code":-32602`)
	}

	replies = exchange(t, serveMocks(t),
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`,
		`{"jsonrpc":"2.0","id":2,"method":"podcast.add","params":{"url":"https://feeds.example/a"}}`,
	)

	require.Len(t, replies, 2)
	assert.Contains(t, replies[1], `"code":-32601`, "a server without the podcast methods")
}

// privateToken is the token of the private feeds the tests send.
const privateToken = "tok-0c55aa19f2"

// TestServerRefusesPrivate covers a private feed that reaches the socket from a client that
// sends it anyway: an add with credentials in the query string or the user info, and an import
// of a list with one, are refused as the client's mistake without reaching the keeper, and the
// refusal does not repeat the address.
func TestServerRefusesPrivate(t *testing.T) {
	t.Parallel()

	conn, _, _ := servePodcastsOnPipe(t)

	replies := exchange(t, conn,
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":11}}`,
		`{"jsonrpc":"2.0","id":2,"method":"podcast.add","params":{"url":"https://p.example/rss?auth=`+
			privateToken+`"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"podcast.add","params":{"url":"https://u:`+privateToken+
			`@p.example/rss"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"podcast.import","params":{"feeds":[{"title":"A","url":"https://a.example/"},`+
			`{"title":"P","url":"https://p.example/rss?auth=`+privateToken+`"}]}}`,
	)

	require.Len(t, replies, 4)

	for _, reply := range replies[1:] {
		assert.Contains(t, reply, `"code":-32602`)
		assert.Contains(t, reply, ErrPrivateFeed.Error())
		assert.NotContains(t, reply, privateToken)
	}
}

// TestPodcastError covers which podcast failures are the client's mistake.
func TestPodcastError(t *testing.T) {
	t.Parallel()

	for _, refusal := range podcastRefusals {
		err := podcastError("act", fmt.Errorf("%w: detail", refusal))
		assert.Equal(t, &Error{Message: refusal.Error() + ": detail", Code: CodeInvalidParams}, err)
	}

	err := podcastError("act", errRefused)
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, "act: refused", err.Error())
}

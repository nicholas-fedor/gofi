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
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// newPlaylistClient returns a greeted client of a server with the playlist methods, over an
// in-memory connection, with a mock controller, a mock player and a mock playlist keeper. The
// server stops when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the client.
//   - *mocks.MockController: the controller mock, which turns shuffle on.
//   - *mocks.MockPlaylistKeeper: the playlist keeper mock.
//   - *mocks.MockPlayer: the player mock, which plays the entries.
func newPlaylistClient(t *testing.T) (*Client, *mocks.MockController, *mocks.MockPlaylistKeeper, *mocks.MockPlayer) {
	t.Helper()

	conn, ctrl, keeper, player := servePlaylistsOnPipe(t)

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	return client, ctrl, keeper, player
}

// servePlaylistsOnPipe runs a server with the playlist methods for one in-memory connection
// and returns the client end.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - net.Conn: the client end of the connection.
//   - *mocks.MockController: the controller mock.
//   - *mocks.MockPlaylistKeeper: the playlist keeper mock.
//   - *mocks.MockPlayer: the player mock.
func servePlaylistsOnPipe(t *testing.T) (
	net.Conn, *mocks.MockController, *mocks.MockPlaylistKeeper, *mocks.MockPlayer,
) {
	t.Helper()

	ctrl, keeper, player := mocks.NewMockController(t), mocks.NewMockPlaylistKeeper(t), mocks.NewMockPlayer(t)
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: ctrl, Player: player, Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: keeper, Favorites: nil, History: nil, Log: &log,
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

	return client, ctrl, keeper, player
}

// mix returns the playlist Mix with count entries of four minutes each.
//
// Parameters:
//   - count: how many entries it holds.
//
// Returns:
//   - playlists.Playlist: the playlist.
func mix(count int) playlists.Playlist {
	return playlists.Playlist{
		Created: time.Unix(1, 0), Updated: time.Unix(2, 0), Name: "Mix", ID: 5, Count: count,
		Duration: time.Duration(count) * 4 * time.Minute,
	}
}

// queued returns a state whose queue holds the songs titled by names, in play order, with the
// one at current playing.
//
// Parameters:
//   - current: the index of the current entry, or -1 for none.
//   - names: the titles.
//
// Returns:
//   - playback.State: the state.
func queued(current int, names ...string) playback.State {
	st := playback.State{Status: playback.StatusPlaying}

	for i, name := range names {
		st.Queue = append(st.Queue, playback.Entry{
			Item: playback.Item{Source: "subsonic:3", Ref: "tr-" + name, Title: name}, ID: uint64(10 - i),
		})
	}

	if current >= 0 {
		st.Current = st.Queue[current].ID
	}

	return st
}

// TestPlaylistChanges covers create, rename, delete, remove and move: each reaches the keeper
// with what the client sent, positions from 0 as they are, and its result comes back with the
// playlist's name, count and length.
func TestPlaylistChanges(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, _, keeper, _ := newPlaylistClient(t)
	want := mix(3)

	keeper.EXPECT().Create(mock.Anything, "Mix").Return(mix(0), nil).Once()
	keeper.EXPECT().Rename(mock.Anything, "Old", "Mix").Return(want, nil).Once()
	keeper.EXPECT().Delete(mock.Anything, "Mix").Return(want, nil).Once()
	keeper.EXPECT().Remove(mock.Anything, "Mix", []int{0, 2}).Return(want, nil).Once()
	keeper.EXPECT().Move(mock.Anything, "Mix", 2, 0).Return(want, nil).Once()

	shown := func(playlist playlists.Playlist) playlists.Playlist {
		return playlists.Playlist{Name: playlist.Name, Count: playlist.Count, Duration: playlist.Duration}
	}

	created, err := client.CreatePlaylist(ctx, "Mix")
	require.NoError(t, err)
	assert.Equal(t, shown(mix(0)), created)

	for _, call := range []func() (playlists.Playlist, error){
		func() (playlists.Playlist, error) { return client.RenamePlaylist(ctx, "Old", "Mix") },
		func() (playlists.Playlist, error) { return client.DeletePlaylist(ctx, "Mix") },
		func() (playlists.Playlist, error) { return client.RemoveFromPlaylist(ctx, "Mix", []int{0, 2}) },
		func() (playlists.Playlist, error) { return client.MoveInPlaylist(ctx, "Mix", 2, 0) },
	} {
		got, callErr := call()
		require.NoError(t, callErr)
		assert.Equal(t, shown(want), got)
	}
}

// TestPlaylistRefusals covers the failures of a change: the playlists' refusals, such as a name
// taken, are the client's mistake with their own message, and any other failure is the
// instance's.
func TestPlaylistRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, _, keeper, _ := newPlaylistClient(t)

	keeper.EXPECT().Create(mock.Anything, "Mix").Return(playlists.Playlist{},
		fmt.Errorf("create playlist: %w: Mix", playlists.ErrExists)).Once()
	keeper.EXPECT().Delete(mock.Anything, "Mix").Return(playlists.Playlist{}, errRefused).Once()

	_, err := client.CreatePlaylist(ctx, "Mix")
	assert.Equal(t, &Error{
		Message: "create playlist: a playlist with that name already exists: Mix", Code: CodeInvalidParams,
	}, err)

	_, err = client.DeletePlaylist(ctx, "Mix")
	assert.Equal(t, &Error{Message: "delete playlist: refused", Code: CodeFailed}, err)
}

// TestAddToPlaylist covers playlist.add: the current item, or every queued item in play order,
// from the instance's state, goes to the keeper, and what it added comes back.
func TestAddToPlaylist(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, ctrl, keeper, _ := newPlaylistClient(t)
	st := queued(1, "C", "A", "B")
	added := playlists.Added{Playlist: mix(4), Added: 1, Skipped: 0}

	ctrl.EXPECT().State(mock.Anything).Return(st, nil).Twice()
	keeper.EXPECT().Add(mock.Anything, "Mix", []playback.Item{st.Queue[1].Item}).Return(added, nil).Once()
	keeper.EXPECT().Add(mock.Anything, "Mix", []playback.Item{st.Queue[0].Item, st.Queue[1].Item, st.Queue[2].Item}).
		Return(playlists.Added{Playlist: mix(7), Added: 3, Skipped: 1}, nil).Once()

	got, err := client.AddToPlaylist(ctx, "Mix", playback.PickCurrent)
	require.NoError(t, err)
	assert.Equal(t, 1, got.Added)
	assert.Equal(t, 4, got.Playlist.Count)

	got, err = client.AddToPlaylist(ctx, "Mix", playback.PickQueue)
	require.NoError(t, err)
	assert.Equal(t, 3, got.Added)
	assert.Equal(t, 1, got.Skipped)
	assert.Equal(t, "Mix", got.Playlist.Name)
}

// TestAddToPlaylistFails covers an add that fails: nothing playing and an unknown pick are the
// client's mistake before the keeper is asked, a station-only add is refused by the keeper, and
// a state that cannot be read fails in the instance.
func TestAddToPlaylistFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, ctrl, keeper, _ := newPlaylistClient(t)

	ctrl.EXPECT().State(mock.Anything).Return(queued(-1, "A"), nil).Once()

	_, err := client.AddToPlaylist(ctx, "Mix", playback.PickCurrent)
	assert.Equal(t, &Error{Message: "nothing is playing", Code: CodeInvalidParams}, err)

	_, err = client.AddToPlaylist(ctx, "Mix", playback.Pick(0))
	assert.Equal(t, &Error{Message: playback.ErrBadPick.Error(), Code: CodeInvalidParams}, err)

	ctrl.EXPECT().State(mock.Anything).Return(queued(0, "A"), nil).Once()
	keeper.EXPECT().Add(mock.Anything, "Mix", mock.Anything).Return(playlists.Added{},
		fmt.Errorf("add to playlist: %w", playlists.ErrNotKept)).Once()

	_, err = client.AddToPlaylist(ctx, "Mix", playback.PickQueue)
	assert.Equal(t, &Error{
		Message: "add to playlist: radio stations are not kept in playlists", Code: CodeInvalidParams,
	}, err)

	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, errRefused).Once()

	_, err = client.AddToPlaylist(ctx, "Mix", playback.PickQueue)
	assert.Equal(t, &Error{Message: "read state: refused", Code: CodeFailed}, err)
}

// TestPlayPlaylist covers playlist.play: the entries that can play replace the queue from the
// first, in the player's shuffle mode, and a shuffled play turns shuffle on and starts at an
// entry of the playlist.
func TestPlayPlaylist(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, ctrl, keeper, player := newPlaylistClient(t)
	items := []playback.Item{
		{Source: "local", Ref: "/music/a.flac", Title: "A"}, {Source: "podcast", Ref: "7", Title: "Seven"},
	}

	keeper.EXPECT().Find(mock.Anything, "mix").Return(mix(3), nil).Twice()
	keeper.EXPECT().Items(mock.Anything, int64(5)).Return(items, 1, nil).Twice()
	player.EXPECT().Play(mock.Anything, items, 0).Return(playback.State{}, nil).Once()

	name, played, skipped, err := client.PlayPlaylist(ctx, "mix")
	require.NoError(t, err)
	assert.Equal(t, "Mix", name)
	assert.Equal(t, 2, played)
	assert.Equal(t, 1, skipped)

	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	player.EXPECT().Play(mock.Anything, items, mock.MatchedBy(func(start int) bool {
		return start >= 0 && start < len(items)
	})).Return(playback.State{}, nil).Once()

	_, played, _, err = client.ShufflePlaylist(ctx, "mix")
	require.NoError(t, err)
	assert.Equal(t, 2, played)
}

// TestPlayPlaylistFails covers a play that fails: a name nothing has, and a playlist with
// nothing that can play, which plays nothing, are the client's mistake, and the keeper's and
// the controller's failures are the instance's.
func TestPlayPlaylistFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, ctrl, keeper, player := newPlaylistClient(t)
	items := []playback.Item{{Source: "local", Ref: "/music/a.flac", Title: "A"}}

	keeper.EXPECT().Find(mock.Anything, "nope").Return(playlists.Playlist{},
		fmt.Errorf("%w: nope", playlists.ErrNoPlaylist)).Once()

	_, _, _, err := client.PlayPlaylist(ctx, "nope") //nolint:dogsled // Only the failure matters here.
	assert.Equal(t, &Error{Message: "no playlist with that name: nope", Code: CodeInvalidParams}, err)

	keeper.EXPECT().Find(mock.Anything, "Mix").Return(mix(2), nil).Times(4)
	keeper.EXPECT().Items(mock.Anything, int64(5)).Return(nil, 2, nil).Once()

	_, _, _, err = client.PlayPlaylist(ctx, "Mix") //nolint:dogsled // Only the failure matters here.
	assert.Equal(t, &Error{Message: playlists.ErrNothingToPlay.Error(), Code: CodeInvalidParams}, err)

	keeper.EXPECT().Items(mock.Anything, int64(5)).Return(nil, 0, errRefused).Once()

	_, _, _, err = client.PlayPlaylist(ctx, "Mix") //nolint:dogsled // Only the failure matters here.
	assert.Equal(t, &Error{Message: "list playlist: refused", Code: CodeFailed}, err)

	keeper.EXPECT().Items(mock.Anything, int64(5)).Return(items, 0, nil).Twice()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(errRefused).Once()

	_, _, _, err = client.ShufflePlaylist(ctx, "Mix") //nolint:dogsled // Only the failure matters here.
	assert.Equal(t, &Error{Message: "set shuffle: refused", Code: CodeFailed}, err)

	player.EXPECT().Play(mock.Anything, items, 0).Return(playback.State{}, fmt.Errorf("play: %w", errRefused)).Once()

	_, _, _, err = client.PlayPlaylist(ctx, "Mix") //nolint:dogsled // Only the failure matters here.
	assert.Equal(t, &Error{Message: "play: refused", Code: CodeFailed}, err)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// favoriteRig is a greeted client of a server with the favorite and history methods, and the
// mocks behind it.
type favoriteRig struct {
	// client is the client.
	client *Client
	// ctrl is the controller mock.
	ctrl *mocks.MockController
	// favs is the favorite keeper mock.
	favs *mocks.MockFavoriteKeeper
	// plays is the history keeper mock.
	plays *mocks.MockHistoryKeeper
}

// errDisk is a write that fails.
var errDisk = errors.New("disk full")

// newFavoriteRig returns a greeted client of a server with the favorite and history methods,
// over an in-memory connection. The server stops when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *favoriteRig: the client and the mocks.
func newFavoriteRig(t *testing.T) *favoriteRig {
	t.Helper()

	rig := &favoriteRig{
		client: nil, ctrl: mocks.NewMockController(t), favs: mocks.NewMockFavoriteKeeper(t),
		plays: mocks.NewMockHistoryKeeper(t),
	}

	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: rig.ctrl, Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t), Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: rig.favs, History: rig.plays, Log: &log,
	})

	ctx, cancel := context.WithCancel(t.Context())
	server, conn := net.Pipe()

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(ctx, server) })

	t.Cleanup(func() {
		cancel()
		_ = conn.Close()
		wg.Wait()
	})

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	rig.client = client

	return rig
}

// angel returns the favorite of the track Angel.
//
// Returns:
//   - favorites.Favorite: the favorite.
func angel() favorites.Favorite {
	return favorites.Favorite{
		Kind: favorites.KindTrack, Source: "navidrome:3", Ref: "tr-Angel", Title: "Angel",
		Artist: "Massive Attack",
	}
}

// TestFavoriteAddCurrent covers marking the current item: the server reads the queue, the keeper
// resolves the target against it, and the favorite comes back with whether it is fresh.
func TestFavoriteAddCurrent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newFavoriteRig(t)
	st := queued(1, "Teardrop", "Angel")
	fav := angel()

	rig.ctrl.EXPECT().State(mock.Anything).Return(st, nil).Once()
	rig.favs.EXPECT().Resolve(mock.Anything, mock.Anything, favorites.Target{Station: "", Kind: favorites.KindTrack}).
		RunAndReturn(func(_ context.Context, queue *playback.Saved, _ favorites.Target) (favorites.Favorite, error) {
			assert.Equal(t, "Angel", queue.Items[queue.Current].Title, "the queue the state shows")

			return fav, nil
		}).Once()
	rig.favs.EXPECT().Add(mock.Anything, &fav).Return(true, nil).Once()

	got, fresh, err := rig.client.AddFavorite(ctx, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.NoError(t, err)
	assert.True(t, fresh)
	assert.Equal(t, []any{favorites.KindTrack, "Angel", "Massive Attack"}, []any{got.Kind, got.Title, got.Artist})
}

// TestFavoriteRemoveStation covers unmarking a station by its name: the server reads no queue,
// and the keeper removes the favorite by its key.
func TestFavoriteRemoveStation(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newFavoriteRig(t)
	target := favorites.Target{Station: "Groove Salad", Kind: favorites.KindStation}
	fav := favorites.Favorite{Kind: favorites.KindStation, Source: "radio", Ref: "7", Title: "Groove Salad"}

	rig.favs.EXPECT().Resolve(mock.Anything, &playback.Saved{}, target).Return(fav, nil).Once()
	rig.favs.EXPECT().Remove(mock.Anything, fav.Key()).Return(false, nil).Once()

	got, removed, err := rig.client.RemoveFavorite(ctx, target)
	require.NoError(t, err)
	assert.False(t, removed)
	assert.Equal(t, favorites.KindStation, got.Kind)
}

// TestFavoriteErrors covers the failures of a favorite call: the client's mistakes, which keep
// their own message, a bad kind, and what failed in the instance.
func TestFavoriteErrors(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	station := favorites.Target{Station: "Groove Salad", Kind: favorites.KindStation}

	for _, refusal := range []error{stations.ErrNoStation, stations.ErrNotAdded, playlists.ErrNothingPlaying} {
		rig := newFavoriteRig(t)
		rig.favs.EXPECT().Resolve(mock.Anything, mock.Anything, station).Return(favorites.Favorite{}, refusal).Once()

		_, _, err := rig.client.AddFavorite(ctx, station)

		var wire *Error
		require.ErrorAs(t, err, &wire)
		assert.Equal(t, CodeInvalidParams, wire.Code)
		assert.Equal(t, refusal.Error(), wire.Message)
	}

	rig := newFavoriteRig(t)

	_, _, err := rig.client.AddFavorite(ctx, favorites.Target{Station: "", Kind: favorites.AnyKind})

	var wire *Error
	require.ErrorAs(t, err, &wire)
	assert.Equal(t, CodeInvalidParams, wire.Code, "a kind the server does not know")

	fav := angel()
	rig.ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, errDisk).Once()
	_, _, err = rig.client.AddFavorite(ctx, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.ErrorContains(t, err, "read state")

	rig.favs.EXPECT().Resolve(mock.Anything, mock.Anything, station).Return(fav, nil).Once()
	rig.favs.EXPECT().Add(mock.Anything, &fav).Return(false, errDisk).Once()
	_, _, err = rig.client.AddFavorite(ctx, station)
	require.ErrorContains(t, err, "disk full")
}

// TestHistoryClear covers clearing the history, whose count comes back, and its failure.
func TestHistoryClear(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newFavoriteRig(t)

	rig.plays.EXPECT().Clear(mock.Anything).Return(12, nil).Once()

	cleared, err := rig.client.ClearHistory(ctx)
	require.NoError(t, err)
	assert.Equal(t, 12, cleared)

	rig.plays.EXPECT().Clear(mock.Anything).Return(0, errDisk).Once()

	_, err = rig.client.ClearHistory(ctx)
	require.ErrorContains(t, err, "disk full")
}

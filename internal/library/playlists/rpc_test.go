// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/playlists/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// rpcRig is a running gofi's playlist methods over a real socket. It has the library they keep, the
// queue an add takes from, and the controller and the player a play drives.
type rpcRig struct {
	// lib is the running gofi's playlists.
	lib *Library
	// remote reaches them over the socket.
	remote Remote
	// shuffler is the controller's shuffle.
	shuffler *mocks.MockShuffler
	// player plays a playlist's entries.
	player *mocks.MockPlayer
	// queue is what an add takes from.
	queue queue.Saved
	// queueErr fails the read of the queue when set.
	queueErr error
	// mu guards queue and queueErr.
	mu sync.Mutex
}

// firstMissing tells every item but the first can play.
type firstMissing struct{}

// errRefused is a failure of the instance.
var errRefused = errors.New("refused")

// Check marks the first item missing and the others available.
//
// Parameters:
//   - _: unused.
//   - items: the items.
//
// Returns:
//   - []availability.Availability: one per item.
//   - error: always nil.
func (firstMissing) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, len(items))
	if len(found) > 0 {
		found[0] = availability.Missing
	}

	return found, nil
}

// newRPCRig serves the playlist methods of a fresh library on a socket until the test ends, and
// returns a client of them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rpcRig: the rig.
func newRPCRig(t *testing.T) *rpcRig {
	t.Helper()

	rig := &rpcRig{shuffler: mocks.NewMockShuffler(t), player: mocks.NewMockPlayer(t), queue: queue.Saved{Current: -1}}
	rig.lib = testLibrary(t, rig.saved)

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, rig.lib, rig.shuffler, rig.player)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	rig.remote = Remote{Client: client}

	return rig
}

// saved reads the rig's queue, or fails with queueErr.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - queue.Saved: the queue.
//   - error: queueErr.
func (r *rpcRig) saved(context.Context) (queue.Saved, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.queue, r.queueErr
}

// setQueue fills the rig's queue with the songs of some titles, in that order. The song at the
// current index is the one playing.
//
// Parameters:
//   - current: the index of the current song, or -1 for none.
//   - names: the titles.
func (r *rpcRig) setQueue(current int, names ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	order := make([]int, 0, len(names))
	for i := range names {
		order = append(order, len(names)-1-i)
	}

	r.queue = queue.Saved{Items: songs(names...), Order: order, Current: current}
}

// shown returns the name, count, and length of a playlist, which is what the socket gives back.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - Playlist: the playlist without its ID and times.
func shown(playlist Playlist) Playlist {
	return Playlist{Name: playlist.Name, Count: playlist.Count, Duration: playlist.Duration}
}

// TestRemoteChanges covers create, rename, delete, remove, and move through the running gofi. Each
// changes its library as a local call would, and comes back with the playlist's name, count, and
// length.
func TestRemoteChanges(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	created, err := rig.remote.Create(ctx, "Old")
	require.NoError(t, err)
	assert.Equal(t, Playlist{Name: "Old"}, created)

	_, err = rig.lib.Add(ctx, "Old", songs("A", "B", "C"))
	require.NoError(t, err)

	renamed, err := rig.remote.Rename(ctx, "old", "Mix")
	require.NoError(t, err)

	local, err := rig.lib.Find(ctx, "Mix")
	require.NoError(t, err)
	assert.Equal(t, shown(local), renamed)

	moved, err := rig.remote.Move(ctx, "Mix", 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, moved.Count)
	assert.Equal(t, []string{"C", "A", "B"}, titles(t, rig.lib, "Mix"))

	removed, err := rig.remote.Remove(ctx, "Mix", []int{0, 2})
	require.NoError(t, err)
	assert.Equal(t, 1, removed.Count)

	_, err = rig.remote.Delete(ctx, local.ID, local.Count)
	refused, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok, "a playlist changed since its question is refused")
	assert.Equal(t, ipc.CodeInvalidParams, refused.Code)
	assert.Contains(t, refused.Message, ErrChanged.Error())

	deleted, err := rig.remote.Delete(ctx, local.ID, removed.Count)
	require.NoError(t, err)
	assert.Equal(t, "Mix", deleted.Name)

	_, err = rig.lib.Find(ctx, "Mix")
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestRemoteRefusals covers the failures of a change. The playlists' refusals, such as a name
// taken, are the caller's mistake with their own message. Any other failure is the running gofi's,
// under what the call was doing.
func TestRemoteRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	_, err := rig.lib.Create(ctx, "Mix")
	require.NoError(t, err)

	_, local := rig.lib.Create(ctx, "Mix")
	require.ErrorIs(t, local, ErrExists)

	_, err = rig.remote.Create(ctx, "Mix")
	assert.Equal(t, &ipc.Error{Message: local.Error(), Code: ipc.CodeInvalidParams}, err)

	require.NoError(t, rig.lib.db.Close())

	_, err = rig.remote.Delete(ctx, 1, 0)

	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
	assert.Contains(t, rpcErr.Message, "delete playlist: ")
}

// TestRemoteAddPicked covers playlist.add. The current item, or every queued item in play order,
// goes from the running gofi's queue to the playlist, and what it added comes back.
func TestRemoteAddPicked(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	_, err := rig.lib.Create(ctx, "Mix")
	require.NoError(t, err)

	rig.setQueue(1, "A", "B", "C")

	added, err := rig.remote.AddPicked(ctx, "Mix", queue.PickCurrent)
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added)
	assert.Equal(t, 1, added.Playlist.Count)

	rig.queue.Items = append(rig.queue.Items, station())
	rig.queue.Order = append(rig.queue.Order, 3)

	added, err = rig.remote.AddPicked(ctx, "Mix", queue.PickQueue)
	require.NoError(t, err)
	assert.Equal(t, 3, added.Added)
	assert.Equal(t, 1, added.Skipped, "the station is left out")
	assert.Equal(t, Playlist{Name: "Mix", Count: 4, Duration: added.Playlist.Duration}, added.Playlist)
	assert.Equal(t, []string{"B", "C", "B", "A"}, titles(t, rig.lib, "Mix"))
}

// TestRemoteAddPickedFails covers an add that fails. Nothing playing, an unknown pick, and a queue
// of stations alone are the caller's mistake. A queue that cannot be read fails in the running
// gofi.
func TestRemoteAddPickedFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	_, err := rig.lib.Create(ctx, "Mix")
	require.NoError(t, err)

	_, err = rig.remote.AddPicked(ctx, "Mix", queue.PickCurrent)
	assert.Equal(t, &ipc.Error{Message: "nothing is playing", Code: ipc.CodeInvalidParams}, err)

	_, err = rig.remote.AddPicked(ctx, "Mix", queue.Pick(0))
	assert.Equal(t, &ipc.Error{Message: queue.ErrBadPick.Error(), Code: ipc.CodeInvalidParams}, err)

	rig.queue = queue.Saved{Items: []queue.Item{station()}, Order: []int{0}, Current: 0}

	_, err = rig.remote.AddPicked(ctx, "Mix", queue.PickQueue)

	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)
	assert.Contains(t, rpcErr.Message, ErrNotKept.Error())

	rig.queueErr = errRefused

	_, err = rig.remote.AddPicked(ctx, "Mix", queue.PickQueue)
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "add to playlist: refused", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
}

// TestRemotePlay covers playlist.play. The entries that can play replace the queue from the first,
// in the player's shuffle mode, and the ones that cannot are counted. A shuffled play turns shuffle
// on and starts at an entry of the playlist.
func TestRemotePlay(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)
	rig.lib.checker = firstMissing{}

	_, err := rig.lib.Create(ctx, "Mix")
	require.NoError(t, err)

	_, err = rig.lib.Add(ctx, "Mix", songs("Gone", "A", "B"))
	require.NoError(t, err)

	playing := mock.MatchedBy(func(items []queue.Item) bool {
		return len(items) == 2 && items[0].Title == "A" && items[1].Title == "B"
	})

	rig.player.EXPECT().Play(mock.Anything, playing, 0).Return(playback.State{}, nil).Once()

	played, err := rig.remote.Play(ctx, "mix", false)
	require.NoError(t, err)
	assert.Equal(t, Played{Name: "Mix", Played: 2, Skipped: 1}, played)

	rig.shuffler.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	rig.player.EXPECT().Play(mock.Anything, playing, mock.MatchedBy(func(start int) bool {
		return start >= 0 && start < 2
	})).Return(playback.State{}, nil).Once()

	played, err = rig.remote.Play(ctx, "Mix", true)
	require.NoError(t, err)
	assert.Equal(t, 2, played.Played)
}

// TestRemotePlayFails covers a play that fails. A name nothing has and a playlist with nothing that
// can play are the caller's mistake. The controller's and the player's failures are the running
// gofi's.
func TestRemotePlayFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	_, err := rig.remote.Play(ctx, "nope", false)
	assert.Equal(t, &ipc.Error{Message: "no playlist with that name: nope", Code: ipc.CodeInvalidParams}, err)

	_, err = rig.lib.Create(ctx, "Mix")
	require.NoError(t, err)

	_, err = rig.remote.Play(ctx, "Mix", false)
	assert.Equal(t, &ipc.Error{Message: errNothingToPlay.Error(), Code: ipc.CodeInvalidParams}, err)

	_, err = rig.lib.Add(ctx, "Mix", songs("A"))
	require.NoError(t, err)

	rig.shuffler.EXPECT().SetShuffle(mock.Anything, true).Return(errRefused).Once()

	_, err = rig.remote.Play(ctx, "Mix", true)
	var rpcErr *ipc.Error

	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "set shuffle: refused", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")

	rig.player.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(playback.State{}, errRefused).Once()

	_, err = rig.remote.Play(ctx, "Mix", false)
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "refused", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// rpcRig is a running gofi's favorite methods over a real socket: the library they keep and the
// queue whose current item a target names.
type rpcRig struct {
	// queueErr fails the read of the queue when set.
	queueErr error
	// lib is the running gofi's favorites.
	lib *Library
	// remote reaches them over the socket.
	remote Remote
	// client is the connection remote calls over.
	client *ipc.Client
	// queue is the running gofi's queue.
	queue queue.Saved
	// mu guards queue and queueErr.
	mu sync.Mutex
}

// newRPCRig serves the favorite methods of a fresh library on a socket until the test ends, and
// returns a client of them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rpcRig: the rig.
func newRPCRig(t *testing.T) *rpcRig {
	t.Helper()

	rig := &rpcRig{queue: queue.Saved{Current: -1}}
	rig.lib = testLibrary(t, rig.saved)

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, rig.lib)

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

	rig.client, rig.remote = client, Remote{Client: client}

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

// play makes the queue hold items, with the last one current.
//
// Parameters:
//   - items: the items.
func (r *rpcRig) play(items ...queue.Item) {
	r.mu.Lock()
	defer r.mu.Unlock()

	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}

	r.queue = queue.Saved{Items: items, Order: order, Current: len(items) - 1}
}

// TestRPCMark covers marking and unmarking over the socket: the running gofi's current item and a
// station by its name. Each call reports whether it changed the favorites, as the library recorded
// it.
func TestRPCMark(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	_, err := stations.NewLibrary(rig.lib.db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	rig.play(song("Angel"), song("Teardrop"))

	fav, added, err := rig.remote.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, KindTrack, fav.Kind)
	assert.Equal(t, "Teardrop", fav.Title)
	assert.Equal(t, "Massive Attack", fav.Artist)

	_, added, err = rig.remote.Mark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.False(t, added, "marking a favorite again changes nothing")

	found, err := rig.lib.Is(ctx, []Key{TrackKey("local", "/music/Teardrop.flac")})
	require.NoError(t, err)
	assert.Len(t, found, 1)

	fav, removed, err := rig.remote.Unmark(ctx, Target{Station: "Groove Salad", Kind: KindStation})
	require.NoError(t, err)
	assert.False(t, removed, "a station that is no favorite stays none")
	assert.Equal(t, "Groove Salad", fav.Title)

	_, removed, err = rig.remote.Unmark(ctx, Target{Station: "", Kind: KindTrack})
	require.NoError(t, err)
	assert.True(t, removed)
}

// TestRPCErrors covers the failures of a favorite call over the socket: the caller's mistakes
// with their own messages, a kind the server does not know, a queue that cannot be read, and a
// closed connection.
func TestRPCErrors(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	rig := newRPCRig(t)

	for _, tt := range []struct {
		// target is what the call names.
		target Target
		// want is the refusal it gets.
		want error
	}{
		{target: Target{Station: "", Kind: KindTrack}, want: queue.ErrNothingPlaying},
		{target: Target{Station: "nope", Kind: KindStation}, want: stations.ErrNoStation},
		{target: Target{Station: "", Kind: AnyKind}, want: errBadKind},
	} {
		_, _, err := rig.remote.Mark(ctx, tt.target)

		wire, ok := errors.AsType[*ipc.Error](err)
		require.True(t, ok, "%v", err)
		assert.Equal(t, ipc.CodeInvalidParams, wire.Code)
		assert.Contains(t, wire.Message, tt.want.Error())
	}

	rig.mu.Lock()
	rig.queueErr = errors.New("queue unreadable")
	rig.mu.Unlock()

	_, _, err := rig.remote.Unmark(ctx, Target{Station: "", Kind: KindTrack})

	wire, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, wire.Code, "the failure is no refusal")
	assert.Equal(t, "change favorite: queue unreadable", wire.Message)

	require.NoError(t, rig.client.Close())

	_, _, err = rig.remote.Mark(ctx, Target{Station: "Groove Salad", Kind: KindStation})
	require.Error(t, err)

	_, _, err = rig.remote.Unmark(ctx, Target{Station: "Groove Salad", Kind: KindStation})
	require.Error(t, err)
}

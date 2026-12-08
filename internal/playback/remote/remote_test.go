// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// TestMain runs the tests away from the real home directory, where a follow finds the socket of
// the gofi running on a data directory.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestClientDrivesTheController covers that the controller receives the client's calls with the
// arguments they were given.
func TestClientDrivesTheController(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl
	ctx := t.Context()
	station := queue.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Groove Salad"}

	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Pause(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Resume(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Stop(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Seek(mock.Anything, 90*time.Second).Return(nil).Once()
	ctrl.EXPECT().SetVolume(mock.Anything, 0.5).Return(nil).Once()
	ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatOne).Return(nil).Once()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()

	timed := sleep.Timer{At: time.UnixMilli(1_800_000_000_000), TrackEnd: false}
	trackEnd := sleep.Timer{At: time.Time{}, TrackEnd: true}

	ctrl.EXPECT().SetSleep(mock.Anything, timed).Return(nil).Once()
	ctrl.EXPECT().SetSleep(mock.Anything, trackEnd).Return(nil).Once()
	ctrl.EXPECT().SetSleep(mock.Anything, sleep.Timer{}).Return(nil).Once()
	ctrl.EXPECT().Remove(mock.Anything, uint64(7)).Return(nil).Once()
	r.stations.EXPECT().Station(mock.Anything, "Groove Salad").Return(station, nil).Once()
	r.stations.EXPECT().Station(mock.Anything, "Nope").Return(queue.Item{}, errRefused).Once()
	ctrl.EXPECT().Play(mock.Anything, []queue.Item{station}, 0).Return(nil).Once()
	expectOpened(ctrl, 1, 1)
	ctrl.EXPECT().Jump(mock.Anything, uint64(8)).Return(nil).Once()

	require.NoError(t, client.Toggle(ctx))
	require.NoError(t, client.Pause(ctx))
	require.NoError(t, client.Resume(ctx))
	require.NoError(t, client.Stop(ctx))
	require.NoError(t, client.Next(ctx))
	require.NoError(t, client.Prev(ctx))
	require.NoError(t, client.Seek(ctx, 90*time.Second))
	require.NoError(t, client.SetVolume(ctx, 0.5))
	require.NoError(t, client.SetRepeat(ctx, queue.RepeatOne))
	require.NoError(t, client.SetShuffle(ctx, true))
	require.NoError(t, client.SetSleep(ctx, timed))
	require.NoError(t, client.SetSleep(ctx, trackEnd))
	require.NoError(t, client.SetSleep(ctx, sleep.Timer{}))
	require.NoError(t, client.Remove(ctx, 7))
	require.NoError(t, client.Jump(ctx, 8))
	require.NoError(t, client.PlayStation(ctx, "Groove Salad"))
	require.Error(t, client.PlayStation(ctx, "Nope"))
}

// TestServerSeekBounds covers a seek any client of the socket sends, in milliseconds. One past
// the longest Duration, about 292 years, reaches the controller as that Duration, and a negative
// one as 0. Neither wraps into a position on the other side.
func TestServerSeekBounds(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	ctx := t.Context()

	r.ctrl.EXPECT().Seek(mock.Anything, time.Duration(math.MaxInt64)).Return(nil).Once()
	r.ctrl.EXPECT().Seek(mock.Anything, time.Duration(0)).Return(nil).Once()

	_, err := ipc.Call(ctx, r.remote.Client, methodSeek, seekParams{PositionMs: math.MaxInt64})
	require.NoError(t, err)

	_, err = ipc.Call(ctx, r.remote.Client, methodSeek, seekParams{PositionMs: math.MinInt64})
	require.NoError(t, err)
}

// TestClientPlayAndAdd covers the files and folders a client names being turned into files and
// then into items on the server before they are played from the first or queued. The server
// rejects no paths, and passes on a failure to expand or resolve them.
func TestClientPlayAndAdd(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl
	ctx := t.Context()
	named := []string{"/m"}
	paths := []string{"/m/a.flac", "/m/b.flac"}
	tracks := []catalog.Track{{Source: "local", Ref: "/m/a.flac"}, {Source: "local", Ref: "/m/b.flac"}}
	resolved := []queue.Item{{Source: "local", Ref: "/m/a.flac"}, {Source: "local", Ref: "/m/b.flac"}}

	r.folders.EXPECT().Expand(mock.Anything, named).Return(paths, nil).Twice()
	r.paths.EXPECT().FileTracks(mock.Anything, paths).Return(tracks, nil).Twice()
	ctrl.EXPECT().Play(mock.Anything, resolved, 0).Return(nil).Once()
	expectOpened(ctrl, 1, 1)
	ctrl.EXPECT().Add(mock.Anything, resolved).Return(nil).Once()

	require.NoError(t, client.Play(ctx, named))
	require.NoError(t, client.Add(ctx, named))

	rpcErr, ok := errors.AsType[*ipc.Error](client.Add(ctx, nil))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)

	r.folders.EXPECT().Expand(mock.Anything, []string{"/gone"}).Return(nil, errRefused).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.Play(ctx, []string{"/gone"}))
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
	assert.Equal(t, "expand paths: refused", rpcErr.Message)

	r.folders.EXPECT().Expand(mock.Anything, paths).Return(paths, nil).Once()
	r.paths.EXPECT().FileTracks(mock.Anything, paths).Return(nil, errRefused).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.Add(ctx, paths))
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
	assert.Equal(t, "resolve paths: refused", rpcErr.Message)
}

// TestClientAddLibrary covers queuing the paths of a large library in one request, several
// megabytes long.
func TestClientAddLibrary(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl

	paths := make([]string, 0, 20_000)
	for i := range cap(paths) {
		paths = append(paths, fmt.Sprintf("/home/user/Music/Some Artist Name/Some Album Title/%05d Track Title.flac", i))
	}

	resolved := []queue.Item{{Source: "local", Ref: paths[0]}}

	r.folders.EXPECT().Expand(mock.Anything, paths).Return(paths, nil).Once()
	r.paths.EXPECT().FileTracks(mock.Anything, paths).
		Return([]catalog.Track{{Source: "local", Ref: paths[0]}}, nil).Once()
	ctrl.EXPECT().Add(mock.Anything, resolved).Return(nil).Once()

	require.NoError(t, client.Add(t.Context(), paths))
}

// TestClientStatus covers the state crossing the socket, and a controller failure arriving as
// a failed call.
func TestClientStatus(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl

	st := playback.State{
		Err: nil,
		Queue: []queue.Entry{{
			Item: queue.Item{
				Source: "local", Ref: "/m/a.flac", Title: "Teardrop", Artist: "Massive Attack",
				Album: "Mezzanine", Year: 1998, Duration: 5*time.Minute + 29*time.Second,
			},
			ID: 3,
		}},
		Version: 12, Current: 3, Position: 61500 * time.Millisecond, Duration: 329 * time.Second,
		Volume: 0.7, Status: playback.StatusPlaying, Repeat: queue.RepeatAll, Shuffle: true,
	}

	ctrl.EXPECT().State(mock.Anything).Return(st, nil).Once()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, errRefused).Once()

	got, err := client.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, statusOf(&st), got)

	_, err = client.Status(t.Context())
	rpcErr, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.Equal(t, "read state: refused", rpcErr.Message)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestClientDrivesTheController covers every client call reaching the controller with the
// arguments it was given.
func TestClientDrivesTheController(t *testing.T) {
	t.Parallel()

	client, ctrl, items := newPipeClient(t)
	ctx := t.Context()
	station := playback.Item{Source: "radio", Ref: "https://radio.example/live", Title: "Groove Salad"}

	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Pause(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Resume(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Stop(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Prev(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Seek(mock.Anything, 90*time.Second).Return(nil).Once()
	ctrl.EXPECT().SetVolume(mock.Anything, 0.5).Return(nil).Once()
	ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	ctrl.EXPECT().Remove(mock.Anything, uint64(7)).Return(nil).Once()
	items.EXPECT().Station(mock.Anything, "Groove Salad").Return(station, nil).Once()
	items.EXPECT().Station(mock.Anything, "Nope").Return(playback.Item{}, errRefused).Once()
	ctrl.EXPECT().Play(mock.Anything, []playback.Item{station}, 0).Return(nil).Once()
	ctrl.EXPECT().Jump(mock.Anything, uint64(8)).Return(nil).Once()

	require.NoError(t, client.Toggle(ctx))
	require.NoError(t, client.Pause(ctx))
	require.NoError(t, client.Resume(ctx))
	require.NoError(t, client.Stop(ctx))
	require.NoError(t, client.Next(ctx))
	require.NoError(t, client.Prev(ctx))
	require.NoError(t, client.Seek(ctx, 90*time.Second))
	require.NoError(t, client.SetVolume(ctx, 0.5))
	require.NoError(t, client.SetRepeat(ctx, playback.RepeatOne))
	require.NoError(t, client.SetShuffle(ctx, true))
	require.NoError(t, client.Remove(ctx, 7))
	require.NoError(t, client.Jump(ctx, 8))
	require.NoError(t, client.PlayStation(ctx, "Groove Salad"))
	require.Error(t, client.PlayStation(ctx, "Nope"))
}

// TestClientPlayAndAdd covers paths being resolved on the server before they are played or
// queued, and the server rejecting no paths or a start outside them.
func TestClientPlayAndAdd(t *testing.T) {
	t.Parallel()

	client, ctrl, items := newPipeClient(t)
	ctx := t.Context()
	paths := []string{"/m/a.flac", "/m/b.flac"}
	resolved := []playback.Item{{Source: "local", Ref: "/m/a.flac"}, {Source: "local", Ref: "/m/b.flac"}}

	items.EXPECT().Items(mock.Anything, paths).Return(resolved, nil).Twice()
	ctrl.EXPECT().Play(mock.Anything, resolved, 1).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, resolved).Return(nil).Once()

	require.NoError(t, client.Play(ctx, paths, 1))
	require.NoError(t, client.Add(ctx, paths))

	rpcErr, ok := errors.AsType[*Error](client.Play(ctx, paths, 2))
	require.True(t, ok)
	assert.Equal(t, CodeInvalidParams, rpcErr.Code)

	rpcErr, ok = errors.AsType[*Error](client.Add(ctx, nil))
	require.True(t, ok)
	assert.Equal(t, CodeInvalidParams, rpcErr.Code)

	items.EXPECT().Items(mock.Anything, paths).Return(nil, errRefused).Once()

	rpcErr, ok = errors.AsType[*Error](client.Add(ctx, paths))
	require.True(t, ok)
	assert.Equal(t, CodeFailed, rpcErr.Code)
	assert.Equal(t, "resolve paths: refused", rpcErr.Message)
}

// TestClientStatus covers the state crossing the socket, and a controller failure arriving as
// a failed call.
func TestClientStatus(t *testing.T) {
	t.Parallel()

	client, ctrl, _ := newPipeClient(t)

	st := playback.State{
		Err: nil,
		Queue: []playback.Entry{{
			Item: playback.Item{
				Source: "local", Ref: "/m/a.flac", Title: "Teardrop", Artist: "Massive Attack",
				Album: "Mezzanine", Year: 1998, Duration: 5*time.Minute + 29*time.Second,
			},
			ID: 3,
		}},
		Version: 12, Current: 3, Position: 61500 * time.Millisecond, Duration: 329 * time.Second,
		Volume: 0.7, Status: playback.StatusPlaying, Repeat: playback.RepeatAll, Shuffle: true,
	}

	ctrl.EXPECT().State(mock.Anything).Return(st, nil).Once()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, errRefused).Once()

	got, err := client.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, statusOf(&st), got)

	_, err = client.Status(t.Context())
	rpcErr, ok := errors.AsType[*Error](err)
	require.True(t, ok)
	assert.Equal(t, "read state: refused", rpcErr.Message)
}

// TestDialNotRunning covers dialing a path where nothing listens, a socket left behind by an
// instance that is gone, and a path too long to connect to.
func TestDialNotRunning(t *testing.T) {
	t.Parallel()

	_, err := Dial(t.Context(), socketPath(t))
	require.ErrorIs(t, err, ErrNotRunning, "no socket")

	path := socketPath(t)

	var config net.ListenConfig

	stale, err := config.Listen(t.Context(), "unix", path)
	require.NoError(t, err)

	unix, ok := stale.(*net.UnixListener)
	require.True(t, ok)
	unix.SetUnlinkOnClose(false)
	require.NoError(t, stale.Close())

	_, err = Dial(t.Context(), path)
	require.ErrorIs(t, err, ErrNotRunning, "stale socket")

	_, err = Dial(t.Context(), "/"+strings.Repeat("s", maxSocketPath))
	require.ErrorIs(t, err, ErrPathTooLong)
}

// TestDialRefused covers a server that refuses the hello: the client gets the protocol error.
func TestDialRefused(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()

	go answerOnce(server, `{"error":{"message":"expected hello","code":2},"jsonrpc":"2.0","id":1}`)

	_, err := greet(t.Context(), conn)
	rpcErr, ok := errors.AsType[*Error](err)
	require.True(t, ok)
	assert.Equal(t, CodeProtocol, rpcErr.Code)
}

// TestCallAfterHangup covers a call failing when the server reads the request and closes the
// connection without answering.
func TestCallAfterHangup(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()

	go func() {
		defer func() { _ = server.Close() }()

		requests := bufio.NewScanner(server)
		if requests.Scan() {
			_, _ = server.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":1},"id":1}` + "\n"))
		}

		requests.Scan()
	}()

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	err = client.Next(t.Context())
	require.ErrorIs(t, err, ErrClosed)
}

// TestCallCanceled covers canceling a call that the server never answers, and a call made
// with a canceled context failing at once.
func TestCallCanceled(t *testing.T) {
	t.Parallel()

	server, conn := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		defer func() { _ = server.Close() }()

		requests := bufio.NewScanner(server)
		if requests.Scan() {
			_, _ = server.Write([]byte(`{"jsonrpc":"2.0","result":{"proto":1},"id":1}` + "\n"))
		}

		// Cancel once the call is in flight, and never answer it.
		if requests.Scan() {
			cancel()
		}

		for requests.Scan() {
		}
	}()

	client, err := greet(t.Context(), conn)
	require.NoError(t, err)

	err = client.Next(ctx)
	require.ErrorIs(t, err, context.Canceled)

	err = client.Next(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

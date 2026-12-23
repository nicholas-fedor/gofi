// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// rig is a [Remote] of a server that serves the playback methods over mocks.
type rig struct {
	// remote calls the server.
	remote Remote
	// ctrl is the controller mock.
	ctrl *mocks.MockController
	// folders is the mock that turns files and folders into files.
	folders *mocks.MockFolderExpander
	// paths is the mock that turns paths into items.
	paths *mocks.MockPathResolver
	// stations is the mock that turns a station's name into its item.
	stations *mocks.MockStationResolver
	// links is the mock that reads what links name.
	links *mocks.MockLinkResolver
}

// errRefused is the error the mocks return to test error handling.
var errRefused = errors.New("refused")

// newRig serves the playback methods over mocks on a socket until the test ends, and returns a
// [Remote] connected to it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the remote and the mocks.
func newRig(t *testing.T) *rig {
	t.Helper()

	r := &rig{
		ctrl: mocks.NewMockController(t), folders: mocks.NewMockFolderExpander(t), paths: mocks.NewMockPathResolver(t),
		stations: mocks.NewMockStationResolver(t), links: mocks.NewMockLinkResolver(t),
	}
	deps := Deps{Ctrl: r.ctrl, Folders: r.folders, Paths: r.paths, Stations: r.stations, Links: r.links}

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, deps)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	r.remote = Remote{Client: client}

	return r
}

// listenGofi binds the socket of the gofi running on a data directory.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - net.Listener: the socket. The caller closes it.
func listenGofi(t *testing.T, data string) net.Listener {
	t.Helper()

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	return ln
}

// serveState serves the playback methods on the socket of the gofi running on a data directory,
// until the returned func or the end of the test stops it, handing each subscription one playing
// state.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - func(): stops serving, which hangs up on every client.
func serveState(t *testing.T, data string) func() {
	t.Helper()

	ln := listenGofi(t, data)

	ctrl := mocks.NewMockController(t)
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(ctx context.Context) (<-chan playback.State, error) {
		states := make(chan playback.State, 1)
		states <- playback.State{Status: playback.StatusPlaying, Volume: 1}

		context.AfterFunc(ctx, func() { close(states) })

		return states, nil
	}).Maybe()

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, Deps{
		Ctrl: ctrl, Folders: mocks.NewMockFolderExpander(t), Paths: mocks.NewMockPathResolver(t),
		Stations: mocks.NewMockStationResolver(t), Links: mocks.NewMockLinkResolver(t),
	})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})

	t.Cleanup(stop)

	return stop
}

// serveConns plays a gofi on the socket of a data directory.
//
// It hands each connection to handle and hangs up once handle returns. It runs until the
// returned func or the end of the test stops it.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - handle: plays the gofi's side of one connection.
//
// Returns:
//   - func(): stops serving and removes the socket.
func serveConns(t *testing.T, data string, handle func(conn net.Conn)) func() {
	t.Helper()

	ln := listenGofi(t, data)

	var wg sync.WaitGroup

	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			handle(conn)

			_ = conn.Close()
		}
	})

	stop := sync.OnceFunc(func() {
		_ = ln.Close()

		wg.Wait()
	})

	t.Cleanup(stop)

	return stop
}

// answerHello plays the gofi's side of a connection that reads the hello and writes the reply
// to it.
//
// Then it waits up to a second for the client's next message or hang-up, since Windows can lose the
// hang-up.
//
// Parameters:
//   - reply: returns the raw response to the client's hello, without a newline.
//
// Returns:
//   - func(net.Conn): the handler that plays gofi's side of one connection.
func answerHello(reply func(hello []byte) string) func(conn net.Conn) {
	return func(conn net.Conn) {
		messages := bufio.NewScanner(conn)
		if !messages.Scan() {
			return
		}

		_, _ = conn.Write([]byte(reply(messages.Bytes()) + "\n"))
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))

		messages.Scan()
	}
}

// acceptHello returns a gofi's acceptance of a client's hello, which speaks the protocol the client
// named.
//
// Parameters:
//   - hello: the client's raw hello.
//
// Returns:
//   - string: the raw response, without a newline, or "" for a hello that does not decode.
func acceptHello(hello []byte) string {
	var request struct {
		Params struct {
			Proto int `json:"proto"`
		} `json:"params"`
	}

	if json.Unmarshal(hello, &request) != nil {
		return ""
	}

	return fmt.Sprintf(`{"jsonrpc":"2.0","result":{"proto":%d,"hostsTerminals":false},"id":1}`,
		request.Params.Proto)
}

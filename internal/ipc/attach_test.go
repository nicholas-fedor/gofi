// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"bufio"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// fakeAttacher plays the TUI of an attach: it records the terminal it got, draws a line on it
// and waits for a resize, then returns what run returns.
type fakeAttacher struct {
	// run decides how the attach ends, given the terminal and the attach's context.
	run func(ctx context.Context, term *tty.Terminal) error
	// got is the terminal the attach brought.
	got tty.Terminal
	// mu guards got.
	mu sync.Mutex
}

// Attach records term and returns what run returns.
func (f *fakeAttacher) Attach(ctx context.Context, term *tty.Terminal) error {
	f.mu.Lock()
	f.got = *term
	f.mu.Unlock()

	return f.run(ctx, term)
}

// terminal returns the terminal the attach brought.
func (f *fakeAttacher) terminal() tty.Terminal {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.got
}

// serveAttach runs a server with attacher on a Unix socket in a temporary folder and returns a
// greeted client of it. The server stops when the test ends.
func serveAttach(t *testing.T, attacher Attacher) *Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t),
		Keeper: mocks.NewMockKeeper(t), Podcasts: nil, Playlists: nil, Favorites: nil, History: nil,
		Attacher: attacher, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// ttyPipes returns two pipes that stand in for a terminal: the read end of the input and the
// write end of the output to pass, and the ends the test keeps.
//

func ttyPipes(t *testing.T) (in, out, keys, screen *os.File) {
	t.Helper()

	in, keys, err := os.Pipe()
	require.NoError(t, err)

	screen, out, err = os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() {
		for _, f := range []*os.File{in, out, keys, screen} {
			_ = f.Close()
		}
	})

	return in, out, keys, screen
}

// TestAttach covers a terminal attaching: the server's attacher gets the terminal's descriptors,
// its environment and its size, draws on the terminal, hears of a resize, and the client's
// Attach returns once the TUI closes.
func TestAttach(t *testing.T) {
	t.Parallel()

	attacher := &fakeAttacher{run: func(_ context.Context, term *tty.Terminal) error {
		_, err := term.Out.WriteString("drawn\n")
		if err != nil {
			return err
		}

		if (<-term.Resized != tty.Size{Width: 100, Height: 30}) {
			return io.ErrUnexpectedEOF
		}

		return nil
	}}
	client := serveAttach(t, attacher)
	in, out, _, screen := ttyPipes(t)

	resized := make(chan tty.Size, 1)
	resized <- tty.Size{Width: 100, Height: 30}

	err := client.Attach(t.Context(), in, out, []string{"TERM=xterm-kitty"}, tty.Size{Width: 80, Height: 24}, resized)
	require.NoError(t, err)

	got := attacher.terminal()
	assert.Equal(t, []string{"TERM=xterm-kitty"}, got.Env)
	assert.Equal(t, tty.Size{Width: 80, Height: 24}, got.Size)

	drawn := make([]byte, len("drawn\n"))
	_, err = io.ReadFull(screen, drawn)
	require.NoError(t, err)
	assert.Equal(t, "drawn\n", string(drawn))
}

// TestAttachReplaced covers another terminal taking the TUI over, which the client hears of.
func TestAttachReplaced(t *testing.T) {
	t.Parallel()

	client := serveAttach(t, &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return ErrReplaced }})
	in, out, _, _ := ttyPipes(t)

	err := client.Attach(t.Context(), in, out, nil, tty.Size{Width: 80, Height: 24}, nil)
	require.ErrorIs(t, err, ErrReplaced)
}

// TestAttachHangup covers the client hanging up, which cancels the TUI's context, and the
// client's Attach returning without an error.
func TestAttachHangup(t *testing.T) {
	t.Parallel()

	started, ended := make(chan struct{}), make(chan struct{})
	client := serveAttach(t, &fakeAttacher{run: func(ctx context.Context, _ *tty.Terminal) error {
		close(started)
		<-ctx.Done()
		close(ended)

		return nil
	}})
	in, out, _, _ := ttyPipes(t)

	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		<-started
		cancel()
	}()

	require.NoError(t, client.Attach(ctx, in, out, nil, tty.Size{Width: 80, Height: 24}, nil))
	<-ended
}

// TestAttachRefused covers the attaches a server refuses: a server that runs its own TUI, a
// terminal with no size or one too big to draw, and a connection that is not a Unix socket.
func TestAttachRefused(t *testing.T) {
	t.Parallel()

	in, out, _, _ := ttyPipes(t)

	err := serveAttach(t, nil).Attach(t.Context(), in, out, nil, tty.Size{Width: 80, Height: 24}, nil)
	require.ErrorContains(t, err, "unknown method attach")

	never := &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return nil }}
	err = serveAttach(t, never).Attach(t.Context(), in, out, nil, tty.Size{Width: 0, Height: 24}, nil)
	require.ErrorContains(t, err, "attach needs a terminal size")

	err = serveAttach(t, never).Attach(t.Context(), in, out, nil, tty.Size{Width: 50_000, Height: 50_000}, nil)
	require.ErrorContains(t, err, "attach needs a terminal size")

	server, conn := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t),
		Keeper: mocks.NewMockKeeper(t), Podcasts: nil, Playlists: nil, Favorites: nil, History: nil,
		Attacher: never, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { srv.serveConn(t.Context(), server) })
	t.Cleanup(func() {
		_ = conn.Close()
		wg.Wait()
	})

	replies := exchange(t, conn,
		`{"jsonrpc":"2.0","method":"hello","params":{"proto":12},"id":1}`,
		`{"jsonrpc":"2.0","method":"attach","params":{"size":{"width":80,"height":24}},"id":2}`,
	)
	require.Len(t, replies, 2)
	assert.Contains(t, replies[1], "attach needs a unix socket")

	pipeClient, _, _ := newPipeClient(t)
	require.ErrorIs(t, pipeClient.Attach(t.Context(), in, out, nil, tty.Size{Width: 80, Height: 24}, nil), errNotUnix)
}

// TestFollowResizes covers resize notifications: the latest size the TUI can draw is kept, and
// sizes it cannot draw and other messages are ignored.
func TestFollowResizes(t *testing.T) {
	t.Parallel()

	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close() })

	go func() {
		_, _ = io.WriteString(client, `{"jsonrpc":"2.0","method":"resize","params":{"width":100,"height":30}}
{"jsonrpc":"2.0","method":"other","params":{"width":90,"height":20}}
{"jsonrpc":"2.0","method":"resize","params":{"width":50000,"height":50000}}
{"jsonrpc":"2.0","method":"resize","params":{"width":0,"height":30}}
`)
		_ = client.Close()
	}()

	resized := make(chan tty.Size, 1)
	followResizes(server, bufio.NewScanner(server), resized)

	assert.Equal(t, tty.Size{Width: 100, Height: 30}, <-resized)
}

// TestReceiveTerminalWithout covers an attach whose message carries no descriptors, which the
// server refuses.
func TestReceiveTerminalWithout(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "s")
	var listener net.ListenConfig

	ln, err := listener.Listen(t.Context(), "unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	var dialer net.Dialer

	dialed, err := dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = dialed.Close() })

	accepted, err := ln.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = accepted.Close() })

	_, err = dialed.Write([]byte{0})
	require.NoError(t, err)

	unix, ok := accepted.(*net.UnixConn)
	require.True(t, ok)

	_, _, err = receiveTerminal(unix)
	require.ErrorIs(t, err, errNoTerminal)
	assert.NotContains(t, err.Error(), "take the terminal")
}

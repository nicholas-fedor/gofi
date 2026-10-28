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

	"github.com/creack/pty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/tty"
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
func serveAttach(t *testing.T, attacher tty.Attacher) *Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Player: nil, Settings: mocks.NewMockConfigurer(t),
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

// ptyTerminal returns a new pseudo-terminal, closed when the test ends: the terminal side to
// pass, and the controlling side the test keeps, which reads what is drawn.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - side: the terminal side.
//   - control: the controlling side.
//

func ptyTerminal(t *testing.T) (side, control *os.File) {
	t.Helper()

	control, side, err := pty.Open()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = side.Close()
		_ = control.Close()
	})

	return side, control
}

// TestAttach covers a terminal attaching: the server's attacher gets the terminal's descriptors,
// the variables of its environment that tell what it draws, and its size. It draws on the
// terminal and hears of a resize, and the client's Attach returns once the TUI closes.
func TestAttach(t *testing.T) {
	t.Parallel()

	attacher := &fakeAttacher{run: func(_ context.Context, term *tty.Terminal) error {
		_, err := term.Out.WriteString("drawn")
		if err != nil {
			return err
		}

		if (<-term.Resized != tty.Size{Width: 100, Height: 30}) {
			return io.ErrUnexpectedEOF
		}

		return nil
	}}
	client := serveAttach(t, attacher)
	side, screen := ptyTerminal(t)

	resized := make(chan tty.Size, 1)
	resized <- tty.Size{Width: 100, Height: 30}

	env := []string{"TERM=xterm-kitty", "GITHUB_TOKEN=secret"}

	err := client.Attach(t.Context(), side, side, env, tty.Size{Width: 80, Height: 24}, resized)
	require.NoError(t, err)

	got := attacher.terminal()
	assert.Equal(t, []string{"TERM=xterm-kitty"}, got.Env, "the server keeps only what tells what the terminal draws")
	assert.Equal(t, tty.Size{Width: 80, Height: 24}, got.Size)

	drawn := make([]byte, len("drawn"))
	_, err = io.ReadFull(screen, drawn)
	require.NoError(t, err)
	assert.Equal(t, "drawn", string(drawn))
}

// TestAttachReplaced covers another terminal taking the TUI over, which the client hears of.
func TestAttachReplaced(t *testing.T) {
	t.Parallel()

	client := serveAttach(t, &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return tty.ErrReplaced }})
	side, _ := ptyTerminal(t)

	err := client.Attach(t.Context(), side, side, nil, tty.Size{Width: 80, Height: 24}, nil)
	require.ErrorIs(t, err, tty.ErrReplaced)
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
	side, _ := ptyTerminal(t)

	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		<-started
		cancel()
	}()

	require.NoError(t, client.Attach(ctx, side, side, nil, tty.Size{Width: 80, Height: 24}, nil))
	<-ended
}

// TestHostsTerminals covers the hello telling the client whether the server runs a TUI on the
// terminals that attach: gofi serve does, and a gofi that runs its own TUI does not.
func TestHostsTerminals(t *testing.T) {
	t.Parallel()

	never := &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return nil }}

	assert.True(t, serveAttach(t, never).HostsTerminals())
	assert.False(t, serveAttach(t, nil).HostsTerminals())
}

// TestAttachRefused covers the attaches a server refuses: a server that runs its own TUI, a
// terminal with no size or one too big to draw, and a connection that is not a Unix socket.
func TestAttachRefused(t *testing.T) {
	t.Parallel()

	side, _ := ptyTerminal(t)

	err := serveAttach(t, nil).Attach(t.Context(), side, side, nil, tty.Size{Width: 80, Height: 24}, nil)
	require.ErrorContains(t, err, "unknown method attach")

	never := &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return nil }}
	err = serveAttach(t, never).Attach(t.Context(), side, side, nil, tty.Size{Width: 0, Height: 24}, nil)
	require.ErrorContains(t, err, "attach needs a terminal size")

	err = serveAttach(t, never).Attach(t.Context(), side, side, nil, tty.Size{Width: 50_000, Height: 50_000}, nil)
	require.ErrorContains(t, err, "attach needs a terminal size")

	server, conn := net.Pipe()
	log := zerolog.Nop()
	srv := NewServer(&ServerOptions{
		Ctrl: mocks.NewMockController(t), Player: nil, Settings: mocks.NewMockConfigurer(t),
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
		`{"jsonrpc":"2.0","method":"hello","params":{"proto":13},"id":1}`,
		`{"jsonrpc":"2.0","method":"attach","params":{"size":{"width":80,"height":24}},"id":2}`,
	)
	require.Len(t, replies, 2)
	assert.Contains(t, replies[1], "attach needs a unix socket")

	pipeClient, err := greet(t.Context(), serveMocks(t))
	require.NoError(t, err)
	require.ErrorIs(t, pipeClient.Attach(t.Context(), side, side, nil, tty.Size{Width: 80, Height: 24}, nil), errNotUnix)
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

// TestReceiveTerminalNotTerminal covers an attach that passes descriptors of pipes rather than a
// terminal, which the server refuses and closes.
func TestReceiveTerminalNotTerminal(t *testing.T) {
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

	in, out, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = in.Close()
		_ = out.Close()
	})

	client, ok := dialed.(*net.UnixConn)
	require.True(t, ok)
	require.NoError(t, sendTerminal(client, in, out))

	server, ok := accepted.(*net.UnixConn)
	require.True(t, ok)

	_, _, err = receiveTerminal(server)
	require.ErrorIs(t, err, errNoTerminal)
}

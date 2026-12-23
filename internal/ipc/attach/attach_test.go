// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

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

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty/ttytest"
)

// fakeAttacher plays the TUI of an attach. It records the terminal it got and returns what its
// run function returns.
type fakeAttacher struct {
	// run decides how the attach ends, given the terminal and the context of the attach.
	run func(ctx context.Context, term *tty.Terminal) error
	// got is the terminal the attach brought.
	got tty.Terminal
	// mu guards got.
	mu sync.Mutex
}

// Attach records term and returns what run returns.
//
// Parameters:
//   - ctx: ends the attach.
//   - term: the terminal.
//
// Returns:
//   - error: what run returns.
func (f *fakeAttacher) Attach(ctx context.Context, term *tty.Terminal) error {
	f.mu.Lock()
	f.got = *term
	f.mu.Unlock()

	return f.run(ctx, term)
}

// terminal returns the terminal the attach brought.
//
// Returns:
//   - tty.Terminal: the terminal.
func (f *fakeAttacher) terminal() tty.Terminal {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.got
}

// serveAttach runs a server on a Unix socket in a temporary folder. The server hosts terminals with
// the [tty.Attacher] passed in, or hosts none when that is nil. serveAttach returns a greeted
// client of the server, which stops when the test ends.
//
// Parameters:
//   - t: the test.
//   - attacher: hosts the terminals, or nil for none.
//
// Returns:
//   - *ipc.Client: the client.
func serveAttach(t *testing.T, attacher tty.Attacher) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var takeover ipc.Takeover

	if attacher != nil {
		takeover = NewHost(attacher, &log)
	}

	srv := ipc.NewServer(&ipc.ServerOptions{
		Takeover: takeover, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestAttach covers a terminal attaching.
//
// The server's [tty.Attacher] gets the terminal's descriptors, its size, and the variables that
// tell what it draws. It writes to the terminal and receives a resize. The client's Attach returns
// once the TUI closes.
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
	side, screen := ttytest.Open(t)

	resized := make(chan tty.Size, 1)
	resized <- tty.Size{Width: 100, Height: 30}

	env := []string{"TERM=xterm-kitty", "GITHUB_TOKEN=secret"}

	err := Attach(t.Context(), client, side, side, env, tty.Size{Width: 80, Height: 24}, resized)
	require.NoError(t, err)

	// An attach whose terminal was not passed to the TUI draws nothing, so the read below would
	// wait.
	got := attacher.terminal()
	require.Equal(t, tty.Size{Width: 80, Height: 24}, got.Size, "the TUI ran on the terminal")
	assert.Equal(t, []string{"TERM=xterm-kitty"}, got.Env, "the server keeps only what tells what the terminal draws")

	ttytest.Shows(t, screen, "drawn")
}

// TestAttachReplaced covers another terminal taking the TUI over, which the client hears of.
func TestAttachReplaced(t *testing.T) {
	t.Parallel()

	client := serveAttach(t, &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return tty.ErrReplaced }})
	side, _ := ttytest.Open(t)

	err := Attach(t.Context(), client, side, side, nil, tty.Size{Width: 80, Height: 24}, nil)
	require.ErrorIs(t, err, tty.ErrReplaced)
}

// TestAttachHangup covers the client hanging up, which cancels the TUI's context. The client's
// Attach returns without an error once the TUI has stopped, and so is done with the terminal.
func TestAttachHangup(t *testing.T) {
	t.Parallel()

	started, ended := make(chan struct{}), make(chan struct{})
	client := serveAttach(t, &fakeAttacher{run: func(ctx context.Context, _ *tty.Terminal) error {
		close(started)
		<-ctx.Done()
		close(ended)

		return nil
	}})
	side, _ := ttytest.Open(t)

	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		<-started
		cancel()
	}()

	require.NoError(t, Attach(ctx, client, side, side, nil, tty.Size{Width: 80, Height: 24}, nil))

	select {
	case <-ended:
	default:
		assert.Fail(t, "the TUI still runs on the terminal")
	}
}

// TestHostsTerminals covers the hello telling the client whether the server runs a TUI on the
// terminals that attach, as gofi serve does and a gofi that runs its own TUI does not.
func TestHostsTerminals(t *testing.T) {
	t.Parallel()

	never := &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return nil }}

	assert.True(t, serveAttach(t, never).HostsTerminals())
	assert.False(t, serveAttach(t, nil).HostsTerminals())
}

// TestAttachRefused covers the attaches a server refuses:
//   - a server that runs its own TUI.
//   - a terminal with no size or one too big to draw.
func TestAttachRefused(t *testing.T) {
	t.Parallel()

	side, _ := ttytest.Open(t)
	size := tty.Size{Width: 80, Height: 24}

	err := Attach(t.Context(), serveAttach(t, nil), side, side, nil, size, nil)
	require.ErrorContains(t, err, "unknown method attach")

	never := &fakeAttacher{run: func(context.Context, *tty.Terminal) error { return nil }}
	err = Attach(t.Context(), serveAttach(t, never), side, side, nil, tty.Size{Width: 0, Height: 24}, nil)
	require.ErrorContains(t, err, "attach needs a terminal size")

	err = Attach(t.Context(), serveAttach(t, never), side, side, nil, tty.Size{Width: 50_000, Height: 50_000}, nil)
	require.ErrorContains(t, err, "attach takes a terminal of at most 1000 columns and 1000 rows")
}

// TestFollowResizes covers resize notifications, of which the latest size is kept, cut to the 1000
// cells each way the TUI draws. A size with no cell and other messages are ignored.
func TestFollowResizes(t *testing.T) {
	t.Parallel()

	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close() })

	go func() {
		_, _ = io.WriteString(client, `{"jsonrpc":"2.0","method":"resize","params":{"width":100,"height":30}}
{"jsonrpc":"2.0","method":"other","params":{"width":90,"height":20}}
{"jsonrpc":"2.0","method":"resize","params":{"width":1200,"height":30}}
{"jsonrpc":"2.0","method":"resize","params":{"width":0,"height":30}}
`)
		_ = client.Close()
	}()

	resized := make(chan tty.Size, 1)
	followResizes(server, bufio.NewScanner(server), resized)

	assert.Equal(t, tty.Size{Width: 1000, Height: 30}, <-resized)
}

// TestReceiveTerminalWithout covers an attach whose message has no descriptors, which the server
// refuses.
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

	if !CanAttach() {
		t.Skip("this system attaches no terminal")
	}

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

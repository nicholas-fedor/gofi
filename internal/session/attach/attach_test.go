// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"testing"

	"github.com/creack/pty"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcattach "github.com/nicholas-fedor/gofi/internal/ipc/attach"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty/ttytest"
)

// errBusy is the failure of the fake service.
var errBusy = errors.New("bus busy")

// fakeService plays gofi's systemd service, installed or not, and failing or not. On Start it runs
// serve.
type fakeService struct {
	// checkErr is what Installed fails with, or nil.
	checkErr error
	// startErr is what Start fails with, or nil.
	startErr error
	// serve runs gofi serve on Start, or is nil to run nothing.
	serve func()
	// installed reports whether the service is installed.
	installed bool
}

// fakeAttacher records the terminal it gets and ends the attach with err.
type fakeAttacher struct {
	// err ends each attach.
	err error
	// got is the terminal of the last attach.
	got tty.Terminal
	// mu guards got.
	mu sync.Mutex
}

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// Installed reports what the fake is set to.
//
// Returns:
//   - bool: whether the service is installed.
//   - error: the check failure, or nil.
func (s *fakeService) Installed(context.Context) (bool, error) {
	return s.installed, s.checkErr
}

// Start runs serve, or fails.
//
// Returns:
//   - error: the start failure, or nil.
func (s *fakeService) Start(context.Context) error {
	if s.startErr != nil {
		return s.startErr
	}

	if s.serve != nil {
		s.serve()
	}

	return nil
}

// Attach records the terminal and returns err.
//
// Parameters:
//   - term: the terminal.
//
// Returns:
//   - error: the failure set, or nil.
func (a *fakeAttacher) Attach(_ context.Context, term *tty.Terminal) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.got = *term

	return a.err
}

// terminal returns the terminal of the last attach.
//
// Returns:
//   - tty.Terminal: the terminal.
func (a *fakeAttacher) terminal() tty.Terminal {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.got
}

// listenOn binds the socket of a data directory, as the gofi that runs on it does.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//
// Returns:
//   - net.Listener: the listener, which the caller closes.
func listenOn(t *testing.T, dataDir string) net.Listener {
	t.Helper()

	resolved, err := dirs.Resolve(dataDir)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	return ln
}

// serveOn returns a function that runs an IPC server on the socket of the data directory, stopped
// when the test ends. The server hosts terminals with the [tty.Attacher], or none when it is nil.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//   - attacher: hosts the terminals, or nil for none.
//
// Returns:
//   - func(): starts the server.
func serveOn(t *testing.T, dataDir string, attacher tty.Attacher) func() {
	t.Helper()

	return func() {
		ln := listenOn(t, dataDir)
		ctx, cancel := context.WithCancel(t.Context())
		log := zerolog.Nop()

		var takeover ipc.Takeover

		if attacher != nil {
			takeover = ipcattach.NewHost(attacher, &log)
		}

		srv := ipc.NewServer(&ipc.ServerOptions{
			Takeover: takeover, Log: &log,
		})

		var wg sync.WaitGroup

		wg.Go(func() { _ = srv.Serve(ctx, ln) })

		t.Cleanup(func() {
			cancel()
			wg.Wait()
		})
	}
}

// ptyFiles returns the terminal side of a new pseudo-terminal of 100x30, closed when the test ends. It
// skips the test on a system that attaches no terminal, such as Windows.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *os.File: the terminal side.
func ptyFiles(t *testing.T) *os.File {
	t.Helper()

	side, _ := ttytest.Open(t)
	require.NoError(t, pty.Setsize(side, &pty.Winsize{Rows: 30, Cols: 100, X: 0, Y: 0}))

	return side
}

// TestOpenWithoutTerminal covers gofi started without a terminal, which runs its own TUI.
func TestOpenWithoutTerminal(t *testing.T) {
	t.Parallel()

	in, out, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = in.Close()
		_ = out.Close()
	})

	opened, err := Open(t.Context(), "", nil, in, out)
	require.NoError(t, err)
	assert.False(t, opened)
}

// TestOpenNothingRuns covers the ways gofi finds nothing to attach to and runs its own TUI:
//   - no service.
//   - a service that is not installed.
//   - a service systemd cannot be asked about.
//   - a data directory of its own, whose gofi serve the service does not run.
func TestOpenNothingRuns(t *testing.T) {
	t.Parallel()

	terminal := ptyFiles(t)
	start := func() { assert.Fail(t, "nothing starts") }

	for _, service := range []Service{
		nil,
		&fakeService{checkErr: nil, startErr: nil, serve: start, installed: false},
		&fakeService{checkErr: errBusy, startErr: nil, serve: start, installed: true},
	} {
		opened, err := Open(t.Context(), t.TempDir(), service, terminal, terminal)
		require.NoError(t, err)
		assert.False(t, opened)
	}
}

// TestOpenNextToOwnTUI covers a gofi that runs its own TUI, which hosts no other. gofi then runs
// its own and reports that one runs already.
func TestOpenNextToOwnTUI(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	serveOn(t, dataDir, nil)()

	terminal := ptyFiles(t)

	opened, err := Open(t.Context(), dataDir, nil, terminal, terminal)
	require.NoError(t, err)
	assert.False(t, opened)
}

// TestOpenRunning covers gofi serve running on a data directory. gofi hands it the terminal with
// its size and the terminal's environment. It returns once the TUI closes, or with the reason
// another terminal took it over.
func TestOpenRunning(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	attacher := &fakeAttacher{err: nil, got: tty.Terminal{}, mu: sync.Mutex{}}
	serveOn(t, dataDir, attacher)()

	terminal := ptyFiles(t)

	opened, err := Open(t.Context(), dataDir, nil, terminal, terminal)
	require.NoError(t, err)
	assert.True(t, opened)
	assert.Equal(t, tty.Size{Width: 100, Height: 30}, attacher.terminal().Size)

	attacher.mu.Lock()
	attacher.err = tty.ErrReplaced
	attacher.mu.Unlock()

	opened, err = Open(t.Context(), dataDir, nil, terminal, terminal)
	require.ErrorIs(t, err, tty.ErrReplaced)
	assert.True(t, opened)
}

// TestOpenStartsService covers gofi serve not running on the default data directory with its
// service installed.
//
// gofi starts the service, waits for gofi serve to answer, and opens its TUI. A service that fails
// to start fails gofi. The tests share the default data directory, so they run one after the other.
func TestOpenStartsService(t *testing.T) {
	terminal := ptyFiles(t)

	failing := &fakeService{checkErr: nil, startErr: errBusy, serve: nil, installed: true}
	_, err := Open(t.Context(), "", failing, terminal, terminal)
	require.ErrorIs(t, err, errBusy)

	attacher := &fakeAttacher{err: nil, got: tty.Terminal{}, mu: sync.Mutex{}}
	service := &fakeService{checkErr: nil, startErr: nil, serve: serveOn(t, "", attacher), installed: true}

	opened, err := Open(t.Context(), "", service, terminal, terminal)
	require.NoError(t, err)
	assert.True(t, opened)
	assert.Equal(t, tty.Size{Width: 100, Height: 30}, attacher.terminal().Size)
}

// TestOpenHangup covers a gofi that hangs up on the hello, such as one that many clients connect to
// at once while it plays. gofi fails and starts no service beside it. The test uses the default data
// directory, so it does not run in parallel.
func TestOpenHangup(t *testing.T) {
	terminal := ptyFiles(t)
	closing := listenOn(t, "")

	t.Cleanup(func() { _ = closing.Close() })

	var wg sync.WaitGroup

	wg.Go(func() {
		conn, err := closing.Accept()
		if assert.NoError(t, err) {
			assert.NoError(t, conn.Close())
		}
	})

	service := &fakeService{
		checkErr: nil, startErr: nil, serve: func() { assert.Fail(t, "nothing starts") }, installed: true,
	}

	opened, err := Open(t.Context(), "", service, terminal, terminal)
	wg.Wait()
	require.ErrorIs(t, err, ipc.ErrClosed)
	assert.False(t, opened)
}

// TestReachUnanswered covers a gofi that is bound to its socket and never answers, such as one stuck
// opening its audio output. The wait for it ends, and it does not count as no gofi running.
func TestReachUnanswered(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	stuck := listenOn(t, dataDir)

	t.Cleanup(func() { _ = stuck.Close() })

	_, err := reach(t.Context(), dataDir, nil, 3*startPoll)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ipc.ErrNotRunning)
}

// TestWaitForService covers a service that starts but whose gofi serve never answers.
func TestWaitForService(t *testing.T) {
	t.Parallel()

	_, err := waitForService(t.Context(), t.TempDir(), 3*startPoll)
	require.ErrorIs(t, err, errNoStart)
}

// TestWaitForServiceRestart covers a gofi serve that hangs up on the wait because it fails to start.
// systemd starts it again, and the wait goes on until the next one answers.
func TestWaitForServiceRestart(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	failing := listenOn(t, dataDir)

	var (
		client  *ipc.Client
		waitErr error
		wg      sync.WaitGroup
	)

	wg.Go(func() { client, waitErr = waitForService(t.Context(), dataDir, startTimeout) })

	conn, err := failing.Accept()
	require.NoError(t, err)
	require.NoError(t, failing.Close())
	require.NoError(t, conn.Close())

	serveOn(t, dataDir, nil)()
	wg.Wait()

	require.NoError(t, waitErr)
	require.NoError(t, client.Close())
}

// TestWaitForServiceFull covers a gofi serve that is up and has too many connections. The wait ends
// at once with that failure, since the service did start.
func TestWaitForServiceFull(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	full := listenOn(t, dataDir)

	t.Cleanup(func() { _ = full.Close() })

	refusal := `{"error":{"message":"gofi has too many connections","code":3},"jsonrpc":"2.0","id":1}` + "\n"

	var wg sync.WaitGroup

	wg.Go(func() {
		conn, err := full.Accept()
		if assert.NoError(t, err) {
			assert.True(t, bufio.NewScanner(conn).Scan(), "the hello")

			_, err = conn.Write([]byte(refusal))
			assert.NoError(t, err)
			assert.NoError(t, conn.Close())
		}
	})

	_, err := waitForService(t.Context(), dataDir, startTimeout)
	wg.Wait()
	require.ErrorIs(t, err, ipc.ErrFull)
}

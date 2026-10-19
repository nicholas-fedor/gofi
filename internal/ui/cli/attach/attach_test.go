// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"context"
	"errors"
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
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// errBusy is the failure of the fake service.
var errBusy = errors.New("bus busy")

// fakeService plays gofi's systemd service: installed or not, failing or not, and on Start it
// runs serve, as systemd would run gofi serve.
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
func (s *fakeService) Installed(context.Context) (bool, error) {
	return s.installed, s.checkErr
}

// Start runs serve, or fails.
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
func (a *fakeAttacher) Attach(_ context.Context, term *tty.Terminal) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.got = *term

	return a.err
}

// terminal returns the terminal of the last attach.
func (a *fakeAttacher) terminal() tty.Terminal {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.got
}

// serveOn returns a function that runs an IPC server with attacher on the socket of dataDir,
// stopped when the test ends.
func serveOn(t *testing.T, dataDir string, attacher ipc.Attacher) func() {
	t.Helper()

	return func() {
		resolved, err := dirs.Resolve(dataDir)
		require.NoError(t, err)
		require.NoError(t, resolved.Ensure())

		ln, err := ipc.Listen(t.Context(), resolved.Socket())
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		log := zerolog.Nop()
		srv := ipc.NewServer(&ipc.ServerOptions{
			Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: mocks.NewMockConfigurer(t),
			Keeper: mocks.NewMockKeeper(t), Podcasts: nil, Playlists: nil, Favorites: nil, History: nil,
			Attacher: attacher, Log: &log,
		})

		var wg sync.WaitGroup

		wg.Go(func() { _ = srv.Serve(ctx, ln) })

		t.Cleanup(func() {
			cancel()
			wg.Wait()
		})
	}
}

// ptyFiles returns the terminal side of a new pseudo-terminal of 100x30, closed when the test
// ends.
func ptyFiles(t *testing.T) *os.File {
	t.Helper()

	ptmx, side, err := pty.Open()
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(side, &pty.Winsize{Rows: 30, Cols: 100, X: 0, Y: 0}))

	t.Cleanup(func() {
		_ = side.Close()
		_ = ptmx.Close()
	})

	return side
}

// TestTerminalEnv covers the variables an attach passes on: those that tell what the terminal
// draws, and none else.
func TestTerminalEnv(t *testing.T) {
	t.Parallel()

	got := terminalEnv([]string{
		"TERM=xterm-kitty", "HOME=/home/user", "KITTY_WINDOW_ID=3", "GITHUB_TOKEN=secret", "COLORTERM=truecolor",
		"TMUX=/tmp/tmux", "LANG=C.UTF-8", "PATH=/usr/bin", "KONSOLE_VERSION=240802",
	})

	assert.Equal(t, []string{
		"TERM=xterm-kitty", "KITTY_WINDOW_ID=3", "COLORTERM=truecolor", "TMUX=/tmp/tmux", "LANG=C.UTF-8",
		"KONSOLE_VERSION=240802",
	}, got)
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

// TestOpenNothingRuns covers the ways gofi finds nothing to attach to and runs its own TUI: no
// service, a service that is not installed, one systemd cannot be asked about, and a data
// directory of its own, whose gofi serve the service does not run.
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

// TestOpenNextToOwnTUI covers a gofi that runs its own TUI, which hosts no other, so gofi runs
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

// TestOpenRunning covers gofi serve running on a data directory: gofi hands it the terminal with
// its size and the terminal's environment, and returns once the TUI closes, or with the reason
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
	attacher.err = ipc.ErrReplaced
	attacher.mu.Unlock()

	opened, err = Open(t.Context(), dataDir, nil, terminal, terminal)
	require.ErrorIs(t, err, ipc.ErrReplaced)
	assert.True(t, opened)
}

// TestOpenStartsService covers gofi serve not running on the default data directory with its
// service installed: gofi starts the service, waits for gofi serve to answer and opens its TUI,
// and a service that fails to start fails gofi. The tests share the default data directory, so
// they run one after the other.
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

// TestWaitForService covers a service that starts but whose gofi serve never answers.
func TestWaitForService(t *testing.T) {
	t.Parallel()

	_, err := waitForService(t.Context(), t.TempDir(), 3*startPoll)
	require.ErrorIs(t, err, ErrNoStart)
}

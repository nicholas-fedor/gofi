// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcattach "github.com/nicholas-fedor/gofi/internal/ipc/attach"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Service is gofi's background service.
type Service interface {
	// Installed reports whether the service is installed.
	Installed(ctx context.Context) (bool, error)
	// Start starts the service, returning before it answers.
	Start(ctx context.Context) error
}

// Waits while the service starts.
const (
	// startTimeout is how long gofi has to answer while it starts.
	startTimeout = 10 * time.Second
	// startPoll is how often the wait tries to connect to gofi serve.
	startPoll = 100 * time.Millisecond
)

// errNoStart is returned when the service started but gofi serve never answered.
var errNoStart = errors.New("the gofi service did not start, see journalctl --user -u gofi")

// Open opens the TUI of gofi serve on the terminal of in and out, and returns once the TUI closes.
// When gofi serve does not run on the default data directory but service is installed, Open starts
// it first.
//
// Parameters:
//   - ctx: cancellation for the wait.
//   - dataDir: the data directory, or "" for the default one, whose service Open may start.
//   - service: gofi's background service, or nil to start none.
//   - in: the terminal's input, such as [os.Stdin].
//   - out: the terminal's output, such as [os.Stdout].
//
// Returns:
//   - bool: whether the TUI opened. It is false when gofi should run its own, because the system
//     cannot pass a terminal over the socket, the input or the output is not a terminal, or there
//     is no gofi serve to attach to. It is false too next to a gofi that runs its own TUI, which
//     then reports that it runs already.
//   - error: the failure, such as [tty.ErrReplaced] after another terminal took the TUI over.
func Open(ctx context.Context, dataDir string, service Service, in, out *os.File) (bool, error) {
	if !ipcattach.CanAttach() || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return false, nil
	}

	client, err := reach(ctx, dataDir, service, startTimeout)

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		return false, nil
	case err != nil:
		return false, err
	default:
	}

	defer func() { _ = client.Close() }()

	if !client.HostsTerminals() {
		// A gofi that runs its own TUI hosts no other, so gofi reports it runs already.
		return false, nil
	}

	return true, attach(ctx, client, in, out)
}

// attach hands the terminal to gofi serve and waits while its TUI runs on it. The terminal's modes
// are put back afterwards, even when gofi serve stopped before it could.
//
// Parameters:
//   - ctx: cancellation for the wait.
//   - client: the greeted client of gofi serve.
//   - in: the terminal's input.
//   - out: the terminal's output.
//
// Returns:
//   - error: the attach failure.
func attach(ctx context.Context, client *ipc.Client, in, out *os.File) error {
	width, height, err := term.GetSize(int(out.Fd()))
	if err != nil {
		return fmt.Errorf("read the terminal size: %w", err)
	}

	state, err := term.GetState(int(in.Fd()))
	if err != nil {
		return fmt.Errorf("read the terminal modes: %w", err)
	}

	//nolint:errcheck // Nothing is left to report to once the TUI closed.
	defer func() { _ = term.Restore(int(in.Fd()), state) }()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	size := tty.Size{Width: width, Height: height}

	err = ipcattach.Attach(ctx, client, in, out, tty.TerminalEnv(os.Environ()), size, watchResizes(ctx, out))
	if err != nil {
		return fmt.Errorf("open gofi: %w", err)
	}

	return nil
}

// reach connects to the gofi serving a data directory. With none running on the default data
// directory and the service installed, it starts the service and waits for gofi serve to answer.
//
// Parameters:
//   - ctx: cancellation for the connection and the wait.
//   - dataDir: the data directory, or "" for the default one.
//   - service: gofi's background service, or nil.
//   - timeout: how long a running gofi has to answer, and then how long a started one has.
//
// Returns:
//   - *ipc.Client: the greeted client.
//   - error: [ipc.ErrNotRunning] when nothing runs or can be started, a failure when the running
//     gofi or the started service does not answer in time, or the connection failure.
func reach(ctx context.Context, dataDir string, service Service, timeout time.Duration) (*ipc.Client, error) {
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client, err := session.Dial(dialCtx, dataDir)

	switch {
	case err == nil:
		return client, nil
	case !errors.Is(err, ipc.ErrNotRunning) || dataDir != "" || service == nil:
		return nil, err //nolint:wrapcheck // session says what failed, and callers check ErrNotRunning.
	default:
	}

	installed, checkErr := service.Installed(ctx)
	if checkErr != nil || !installed {
		return nil, ipc.ErrNotRunning
	}

	err = service.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start the gofi service: %w", err)
	}

	return waitForService(ctx, dataDir, timeout)
}

// waitForService waits for gofi serve to answer once its service starts.
//
// Parameters:
//   - ctx: cancellation for the wait.
//   - dataDir: the data directory.
//   - timeout: how long gofi serve has to answer.
//
// Returns:
//   - *ipc.Client: the greeted client.
//   - error: a failure when gofi serve does not answer in time, or the connection failure.
func waitForService(ctx context.Context, dataDir string, timeout time.Duration) (*ipc.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(startPoll)
	defer ticker.Stop()

	for {
		client, err := session.Dial(ctx, dataDir)

		switch {
		case err == nil:
			return client, nil
		case ctx.Err() != nil, timedOut(err):
			// The dial can meet the wait's deadline before ctx reports it.
			return nil, errNoStart
		case !errors.Is(err, ipc.ErrNotRunning) && !errors.Is(err, ipc.ErrClosed):
			return nil, err //nolint:wrapcheck // session says what failed.
		default:
			// gofi serve is not up yet, or it hung up as it failed to start, and systemd starts it again.
		}

		select {
		case <-ctx.Done():
			return nil, errNoStart
		case <-ticker.C:
		}
	}
}

// timedOut reports whether a dial failed on its deadline.
//
// Parameters:
//   - err: the dial failure.
//
// Returns:
//   - bool: whether err is a timeout.
func timedOut(err error) bool {
	var netErr net.Error

	return errors.As(err, &netErr) && netErr.Timeout()
}

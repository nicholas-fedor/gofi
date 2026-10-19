// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// Service is gofi's background service, as systemd runs it.
type Service interface {
	// Installed reports whether the service is installed.
	Installed(ctx context.Context) (bool, error)
	// Start starts the service, returning before it answers.
	Start(ctx context.Context) error
}

// Waits while the service starts.
const (
	// startTimeout is how long gofi serve has to answer once its service starts.
	startTimeout = 10 * time.Second
	// startPoll is how often the wait asks whether gofi serve answers yet.
	startPoll = 100 * time.Millisecond
)

// ErrNoStart is returned when the service started but gofi serve never answered.
var ErrNoStart = errors.New("the gofi service did not start, see journalctl --user -u gofi")

// envNames are the environment variables an attach passes on, which tell what the terminal
// can draw. No other variable leaves this process.
var envNames = []string{
	"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TMUX", "STY", "ZELLIJ", "NO_COLOR",
	"CLICOLOR", "CLICOLOR_FORCE", "LANG", "LC_ALL", "LC_CTYPE", "WT_SESSION",
}

// envPrefixes start the names of the variables terminals set to name themselves, which an
// attach passes on too.
var envPrefixes = []string{"KITTY_", "GHOSTTY_", "WEZTERM_", "KONSOLE_", "VTE_"}

// Open opens the TUI of gofi serve on the terminal of in and out, and returns once the TUI
// closes. When gofi serve does not run on the default data directory but service is installed,
// Open starts it first.
//
// Parameters:
//   - ctx: cancellation for the wait.
//   - dataDir: the data directory, or "" for the default one, whose service Open may start.
//   - service: gofi's background service, or nil to start none.
//   - in: the terminal's input, such as [os.Stdin].
//   - out: the terminal's output, such as [os.Stdout].
//
// Returns:
//   - bool: whether the TUI opened, false when gofi should run its own, as it does without a
//     terminal or a gofi serve to attach to, on a system that cannot pass a terminal over the
//     socket, and next to a gofi that runs its own TUI, which then reports that it runs already.
//   - error: the failure, such as [ipc.ErrReplaced] after another terminal took the TUI over.
func Open(ctx context.Context, dataDir string, service Service, in, out *os.File) (bool, error) {
	if !ipc.CanAttach() || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return false, nil
	}

	client, err := reach(ctx, dataDir, service)

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		return false, nil
	case err != nil:
		return false, err
	default:
	}

	defer func() { _ = client.Close() }()

	err = attach(ctx, client, in, out)

	var refused *ipc.Error

	if errors.As(err, &refused) && refused.Code == ipc.CodeMethodNotFound {
		// A gofi that runs its own TUI hosts no other, so gofi reports it runs already.
		return false, nil
	}

	return true, err
}

// attach hands the terminal to gofi serve and waits while its TUI runs on it. The terminal's
// modes are put back afterwards, even when gofi serve stopped before it could.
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

	err = client.Attach(ctx, in, out, terminalEnv(os.Environ()), size, watchResizes(ctx, out))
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
//
// Returns:
//   - *ipc.Client: the greeted client.
//   - error: [ipc.ErrNotRunning] when nothing runs or can be started, [ErrNoStart], or the
//     connection failure.
func reach(ctx context.Context, dataDir string, service Service) (*ipc.Client, error) {
	client, err := owner.Dial(ctx, dataDir)

	switch {
	case err == nil:
		return client, nil
	case !errors.Is(err, ipc.ErrNotRunning) || dataDir != "" || service == nil:
		return nil, err //nolint:wrapcheck // owner says what failed, and callers check ErrNotRunning.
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

	return waitForService(ctx, dataDir, startTimeout)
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
//   - error: [ErrNoStart] when gofi serve does not answer in time, or the connection failure.
func waitForService(ctx context.Context, dataDir string, timeout time.Duration) (*ipc.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(startPoll)
	defer ticker.Stop()

	for {
		client, err := owner.Dial(ctx, dataDir)

		switch {
		case err == nil:
			return client, nil
		case ctx.Err() != nil, timedOut(err):
			// The dial can meet the wait's deadline before ctx reports it.
			return nil, ErrNoStart
		case !errors.Is(err, ipc.ErrNotRunning):
			return nil, err //nolint:wrapcheck // owner says what failed.
		default:
		}

		select {
		case <-ctx.Done():
			return nil, ErrNoStart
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

// terminalEnv returns the variables of env that tell what the terminal can draw.
//
// Parameters:
//   - env: the environment, as [os.Environ] gives it.
//
// Returns:
//   - []string: the variables envNames and envPrefixes name, in env's order.
func terminalEnv(env []string) []string {
	kept := make([]string, 0, len(envNames))

	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		named := slices.Contains(envNames, name)
		prefixed := slices.ContainsFunc(envPrefixes, func(prefix string) bool {
			return strings.HasPrefix(name, prefix)
		})

		if named || prefixed {
			kept = append(kept, entry)
		}
	}

	return kept
}

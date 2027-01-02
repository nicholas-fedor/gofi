// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

// Spec says what a [Term] runs and how large its terminal is.
type Spec struct {
	// Binary is the program to run.
	Binary string
	// Dir is the program's working directory.
	Dir string
	// Args are the arguments after the program.
	Args []string
	// Env is the program's whole environment, as KEY=value entries.
	Env []string
	// Width is the terminal width in cells. Zero means 80.
	Width int
	// Height is the terminal height in cells. Zero means 24.
	Height int
}

// Term is gofi running in a pseudo-terminal, whose output feeds an in-memory terminal emulator that
// the caller reads as text. The emulator answers gofi's terminal queries, such as the background
// color.
type Term struct {
	// waitErr is the exit error of gofi, set before exited is closed.
	waitErr error
	// cmd is the gofi process.
	cmd *exec.Cmd
	// pty is the controlling side of the pseudo-terminal.
	pty *os.File
	// emu is the terminal emulator, guarded by mu.
	emu *cvt.Emulator
	// cancel stops gofi with SIGTERM and then SIGKILL.
	cancel context.CancelFunc
	// changed receives a value when output arrives, without blocking the pump.
	changed chan struct{}
	// exited is closed when gofi has exited.
	exited chan struct{}
	// pumped is closed when the terminal output has ended.
	pumped chan struct{}
	// output is everything gofi wrote, with its escape sequences, guarded by mu.
	output []byte
	// pumps tracks the goroutines that move bytes and wait for gofi.
	pumps sync.WaitGroup
	// closeOnce makes Close run once.
	closeOnce sync.Once
	// closeErr is the result of Close.
	closeErr error
	// mu guards emu and output.
	mu sync.Mutex
	// writeMu keeps key presses and query answers from interleaving.
	writeMu sync.Mutex
}

// Terminal defaults and limits.
const (
	// defaultWidth is the terminal width when none is given.
	defaultWidth = 80
	// defaultHeight is the terminal height when none is given.
	defaultHeight = 24
	// reportTail is how much of the raw output a failure report shows.
	reportTail = 64 << 10
	// readBuffer is the size of one read from the terminal.
	readBuffer = 32 << 10
	// quitTimeout is how long Close waits for gofi to quit on ctrl+c.
	quitTimeout = 10 * time.Second
	// killDelay is how long gofi has to exit on SIGTERM before SIGKILL.
	killDelay = 5 * time.Second
	// drainTimeout is how long Close waits for the last output after gofi exits.
	drainTimeout = 2 * time.Second
	// promptTimeout is how long Answer waits for its prompt and types.
	promptTimeout = 30 * time.Second
	// promptSettle is how long AwaitPrompt waits after a prompt shows.
	//
	// A prompt the TUI asks on the terminal it hands over can show before the TUI's own input
	// reader has let go of the terminal, and that reader would take the first keys typed.
	promptSettle = 200 * time.Millisecond
	// readyTimeout is how long Ready waits for the TUI to show.
	readyTimeout = 30 * time.Second
)

var (
	// errNoQuit is returned by [Term.Close] when gofi did not quit on ctrl+c.
	errNoQuit = errors.New("gofi did not quit on ctrl+c")
	// errPanic is returned by [Term.Close] when gofi printed a panic.
	errPanic = errors.New("gofi panicked")
	// ErrExited is returned by [Term.Wait] when gofi exits first, and for keys and mouse input once gofi has
	// exited.
	ErrExited = errors.New("gofi exited")
)

// Close quits gofi with ctrl+c, which quits from every view.
//
// It stops gofi with SIGTERM and then SIGKILL when ctrl+c does not work. Close is safe to call more
// than once.
//
// Returns:
//   - error: a failure when gofi did not quit on ctrl+c or when it panicked, or the exit error,
//     each with the end of the output.
func (t *Term) Close() error {
	t.closeOnce.Do(func() { t.closeErr = t.shutdown() })

	return t.closeErr
}

// Ready waits until gofi shows its TUI in the alternate screen, or exits first.
//
// Parameters:
//   - ctx: bounds the wait, within 30 seconds.
//
// Returns:
//   - error: ctx's error when the TUI never shows.
func (t *Term) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		t.mu.Lock()

		alt := t.emu.IsAltScreen()
		t.mu.Unlock()

		if alt {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for the TUI: %w\n%s", ctx.Err(), t.report())
		case <-t.exited:
			return nil
		case <-t.changed:
		case <-ticker.C:
		}
	}
}

// WaitExit waits for gofi to exit on its own, such as after q.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - error: ctx's error while gofi runs, the exit error, or a failure when gofi panicked.
func (t *Term) WaitExit(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait for gofi to exit: %w", ctx.Err())
	case <-t.exited:
	}

	select {
	case <-t.pumped:
	case <-time.After(drainTimeout):
	}

	return t.result(true)
}

// quit sends ctrl+c unless gofi has exited, and waits for it to exit.
//
// Returns:
//   - bool: whether gofi exited within 10 seconds.
func (t *Term) quit() bool {
	select {
	case <-t.exited:
		return true
	default:
	}

	// A failed write means gofi is going away anyway, which the wait below sees.
	_ = t.write(ctrlC) //nolint:errcheck // The wait below reports a gofi that did not quit.

	select {
	case <-t.exited:
		return true
	case <-time.After(quitTimeout):
		return false
	}
}

// report returns the last 64 KiB gofi wrote to the terminal, without escape sequences, for a failure
// report.
//
// Returns:
//   - string: the end of the output.
func (t *Term) report() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return ansi.Strip(string(t.output[max(len(t.output)-reportTail, 0):]))
}

// result describes how gofi ended.
//
// Parameters:
//   - clean: whether gofi quit on ctrl+c.
//
// Returns:
//   - error: a failure when gofi did not quit on ctrl+c or when it panicked, or the exit error,
//     each with the end of the output, or nil for a clean quit.
func (t *Term) result(clean bool) error {
	output := t.report()

	switch {
	case !clean:
		return fmt.Errorf("%w\n%s", errNoQuit, output)
	case t.waitErr != nil:
		return fmt.Errorf("%w: %w\n%s", ErrExited, t.waitErr, output)
	case containsPanic(output):
		return fmt.Errorf("%w\n%s", errPanic, output)
	default:
		return nil
	}
}

// shutdown quits gofi, ends the pumps, and reports how gofi ended.
//
// Returns:
//   - error: the result for Close.
func (t *Term) shutdown() error {
	clean := t.quit()
	if !clean {
		t.cancel()
	}

	<-t.exited
	t.cancel()

	// The output ends once nothing else holds the terminal, which closing it forces.
	select {
	case <-t.pumped:
	case <-time.After(drainTimeout):
	}

	closeErr := t.pty.Close()

	input, ok := t.emu.InputPipe().(io.Closer)
	if ok {
		closeErr = errors.Join(closeErr, input.Close())
	}

	t.pumps.Wait()

	return errors.Join(t.result(clean), closeErr)
}

// Spawn starts a program in a new terminal and the goroutines that serve it.
//
// Parameters:
//   - ctx: the parent of the program's context, whose cancellation the program does not see.
//   - spec: the program, its environment, and the terminal size.
//
// Returns:
//   - *Term: the running program.
//   - error: the start failure.
func Spawn(ctx context.Context, spec *Spec) (*Term, error) {
	width, height := spec.Width, spec.Height
	if width <= 0 {
		width = defaultWidth
	}

	if height <= 0 {
		height = defaultHeight
	}

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	cmd := exec.CommandContext(runCtx, spec.Binary, spec.Args...) //nolint:gosec // The binary under test.

	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = killDelay

	ptmx, err := pty.StartWithSize(cmd, winsize(width, height))
	if err != nil {
		cancel()

		return nil, fmt.Errorf("start gofi: %w", err)
	}

	term := &Term{
		waitErr: nil, cmd: cmd, pty: ptmx, emu: newEmulator(width, height),
		cancel: cancel, changed: make(chan struct{}, 1), exited: make(chan struct{}),
		pumped: make(chan struct{}), output: nil, pumps: sync.WaitGroup{}, closeOnce: sync.Once{},
		closeErr: nil, mu: sync.Mutex{}, writeMu: sync.Mutex{},
	}

	term.pumps.Go(term.pumpOutput)
	term.pumps.Go(term.pumpAnswers)
	term.pumps.Go(term.reap)

	return term, nil
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec" //nolint:depguard // The harness builds and runs the gofi binary under test.
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// Options configures a gofi run in a terminal.
type Options struct {
	// Setup prepares the sandbox before gofi starts, such as with [SeedLibrary], or is nil.
	Setup func(ctx context.Context, sb *Sandbox) error
	// Binary is the gofi binary from [Build].
	Binary string
	// Passphrase answers the secrets passphrase prompt gofi shows at start. gofi shows it when a
	// music server was added or a scrobbling service linked with the file backend. Empty means
	// gofi asks nothing.
	Passphrase string
	// Args are the arguments after gofi.
	Args []string
	// Env holds KEY=value variables that override the sandbox defaults.
	Env []string
	// Width is the terminal width in cells. Zero means 80.
	Width int
	// Height is the terminal height in cells. Zero means 24.
	Height int
	// Keep leaves the sandbox on disk after Close, so its files can be read once gofi quits.
	// [Start] removes it when the test ends, after gofi closes.
	Keep bool
}

// Term is gofi running in a pseudo-terminal, whose output feeds an in-memory terminal emulator
// that the caller reads as text. The emulator answers gofi's terminal queries, such as the
// background color, as a dark terminal would.
type Term struct {
	// waitErr is the exit error of gofi, set before exited is closed.
	waitErr error
	// cmd is the gofi process.
	cmd *exec.Cmd
	// pty is the controlling side of the pseudo-terminal.
	pty *os.File
	// emu is the terminal emulator, guarded by mu.
	emu *vt.Emulator
	// sandbox is gofi's isolated home.
	sandbox *Sandbox
	// cancel stops gofi with SIGTERM, then SIGKILL.
	cancel context.CancelFunc
	// changed receives a value when output arrives, without blocking the pump.
	changed chan struct{}
	// exited is closed when gofi has exited.
	exited chan struct{}
	// pumped is closed when the terminal output has ended.
	pumped chan struct{}
	// output is the tail of the raw output, guarded by mu.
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
	// passphrase is the secrets file's passphrase, which Close looks for in the sandbox's files
	// with the fakes' credentials.
	passphrase string
	// keep leaves the sandbox on disk after Close.
	keep bool
}

// Terminal defaults and limits.
const (
	// defaultWidth is the terminal width when none is given.
	defaultWidth = 80
	// defaultHeight is the terminal height when none is given.
	defaultHeight = 24
	// outputTail is how much raw output is kept for failure reports.
	outputTail = 64 << 10
	// readBuffer is the size of one read from the terminal.
	readBuffer = 32 << 10
	// quitTimeout is how long Close waits for gofi to quit on ctrl+c.
	quitTimeout = 10 * time.Second
	// killDelay is how long gofi has to exit on SIGTERM before SIGKILL.
	killDelay = 5 * time.Second
	// drainTimeout is how long Close waits for the last output after gofi exits.
	drainTimeout = 2 * time.Second
	// promptTimeout is how long Launch waits for the passphrase prompt, and how long Answer waits for
	// its prompt and types.
	promptTimeout = 30 * time.Second
	// promptSettle is how long Answer waits after a prompt shows before it types. A prompt the TUI
	// asks on the terminal it hands over can show before the TUI's own input reader has let go of
	// the terminal, and that reader would take the first keys typed.
	promptSettle = 200 * time.Millisecond
	// readyTimeout is how long Launch waits for the TUI to show.
	readyTimeout = 30 * time.Second
	// passphrasePrompt is what gofi asks before it unlocks the secrets file.
	passphrasePrompt = "Secrets passphrase:"
)

var (
	// ErrNoQuit is returned by [Term.Close] when gofi did not quit on ctrl+c.
	ErrNoQuit = errors.New("gofi did not quit on ctrl+c")
	// ErrPanic is returned by [Term.Close] when gofi printed a panic.
	ErrPanic = errors.New("gofi panicked")
	// ErrExited is returned by [Term.Wait] when gofi exits first.
	ErrExited = errors.New("gofi exited")
)

// Launch creates a sandbox and runs opts.Setup in it. Then it starts gofi in a terminal of the
// given size. It returns once gofi shows its TUI in the alternate screen or once gofi exits
// first. In the alternate screen, key presses reach gofi as keys rather than signals. gofi runs
// until [Term.Close], whatever happens to ctx.
//
// Parameters:
//   - ctx: bounds the setup, the passphrase prompt and the wait for the TUI.
//   - opts: the binary, the setup and the terminal.
//
// Returns:
//   - *Term: the running gofi, which the caller closes.
//   - error: the sandbox, setup or start failure, or a TUI that never showed.
func Launch(ctx context.Context, opts *Options) (*Term, error) {
	sb, err := NewSandbox(opts.Binary, opts.Env)
	if err != nil {
		return nil, err
	}

	if opts.Setup != nil {
		err = opts.Setup(ctx, sb)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("set up: %w", err), sb.Remove())
		}
	}

	term, err := spawn(ctx, sb, opts)
	if err != nil {
		return nil, errors.Join(err, sb.Remove())
	}

	if opts.Passphrase != "" {
		_, err = term.Answer(ctx, passphrasePrompt, opts.Passphrase)
		if err != nil {
			return nil, errors.Join(err, term.Close())
		}
	}

	err = term.ready(ctx)
	if err != nil {
		return nil, errors.Join(err, term.Close())
	}

	return term, nil
}

// LaunchIn runs gofi in a new pseudo-terminal in a sandbox the caller owns, such as one where
// gofi serve runs. It waits until the TUI shows. Close leaves the sandbox as it is.
//
// Parameters:
//   - ctx: bounds the start, and is the parent of gofi's context.
//   - sb: the sandbox.
//   - opts: the arguments and the terminal size. Setup, Binary and Keep are not used.
//
// Returns:
//   - *Term: the running gofi, which the caller closes.
//   - error: the start failure, or a TUI that never showed.
func LaunchIn(ctx context.Context, sb *Sandbox, opts *Options) (*Term, error) {
	kept := *opts

	kept.Keep = true

	term, err := spawn(ctx, sb, &kept)
	if err != nil {
		return nil, err
	}

	err = term.ready(ctx)
	if err != nil {
		return nil, errors.Join(err, term.Close())
	}

	return term, nil
}

// Close quits gofi with ctrl+c, which quits from every view. Then it removes the sandbox unless
// [Options.Keep] is set. It stops gofi with SIGTERM and then SIGKILL when ctrl+c does not
// work. Before the sandbox goes, Close looks in every file of it for the credentials of the
// fakes and for the secrets file's passphrase. Close is safe to call more than once.
//
// Returns:
//   - error: [ErrNoQuit], the exit error or [ErrPanic], each with the end of the output. A leak
//     gives [ErrLeak].
func (t *Term) Close() error {
	t.closeOnce.Do(func() { t.closeErr = t.shutdown() })

	return t.closeErr
}

// Sandbox returns gofi's isolated home.
//
// Returns:
//   - *Sandbox: the sandbox.
func (t *Term) Sandbox() *Sandbox {
	return t.sandbox
}

// WaitExit waits for gofi to exit on its own, such as after q.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - error: ctx's error while gofi runs, the exit error, or [ErrPanic].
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

// ready waits until gofi shows its TUI in the alternate screen, or exits first.
//
// Parameters:
//   - ctx: bounds the wait, within 30 seconds.
//
// Returns:
//   - error: ctx's error when the TUI never shows.
func (t *Term) ready(ctx context.Context) error {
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
			return fmt.Errorf("wait for the TUI: %w\n%s", ctx.Err(), t.Output())
		case <-t.exited:
			return nil
		case <-t.changed:
		case <-ticker.C:
		}
	}
}

// result describes how gofi ended.
//
// Parameters:
//   - clean: whether gofi quit on ctrl+c.
//
// Returns:
//   - error: [ErrNoQuit], the exit error or [ErrPanic], each with the end of the output. A
//     clean quit gives nil.
func (t *Term) result(clean bool) error {
	output := t.Output()

	switch {
	case !clean:
		return fmt.Errorf("%w\n%s", ErrNoQuit, output)
	case t.waitErr != nil:
		return fmt.Errorf("%w: %w\n%s", ErrExited, t.waitErr, output)
	case containsPanic(output):
		return fmt.Errorf("%w\n%s", ErrPanic, output)
	default:
		return nil
	}
}

// shutdown quits gofi, ends the pumps and reports how gofi ended.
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

	err := t.result(clean)
	if err != nil {
		err = fmt.Errorf("%w%s", err, t.sandbox.logReport())
	}

	err = errors.Join(err, closeErr, t.sandbox.checkLeaks(t.passphrase))

	if !t.keep {
		err = errors.Join(err, t.sandbox.Remove())
	}

	return err
}

// spawn starts gofi in a new terminal and the goroutines that serve it.
//
// Parameters:
//   - ctx: the parent of gofi's context, whose cancellation gofi does not see.
//   - sb: the sandbox.
//   - opts: the arguments and the terminal size.
//
// Returns:
//   - *Term: the running gofi.
//   - error: the start failure.
func spawn(ctx context.Context, sb *Sandbox, opts *Options) (*Term, error) {
	width, height := opts.Width, opts.Height
	if width <= 0 {
		width = defaultWidth
	}

	if height <= 0 {
		height = defaultHeight
	}

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	cmd := exec.CommandContext(runCtx, sb.Binary, opts.Args...) //nolint:gosec // The binary under test.

	cmd.Dir = sb.Home
	cmd.Env = sb.Env()
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = killDelay

	ptmx, err := pty.StartWithSize(cmd, winsize(width, height))
	if err != nil {
		cancel()

		return nil, fmt.Errorf("start gofi: %w", err)
	}

	term := &Term{
		waitErr: nil, cmd: cmd, pty: ptmx, emu: vt.NewEmulator(width, height), sandbox: sb,
		cancel: cancel, changed: make(chan struct{}, 1), exited: make(chan struct{}),
		pumped: make(chan struct{}), output: nil, pumps: sync.WaitGroup{}, closeOnce: sync.Once{},
		closeErr: nil, mu: sync.Mutex{}, writeMu: sync.Mutex{}, passphrase: opts.Passphrase, keep: opts.Keep,
	}

	term.pumps.Go(term.pumpOutput)
	term.pumps.Go(term.pumpAnswers)
	term.pumps.Go(term.reap)

	return term, nil
}

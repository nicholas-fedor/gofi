// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Options configures a gofi run in a.
type Options struct {
	// Setup prepares the sandbox before gofi starts, such as with [SeedLibrary], or is nil.
	Setup func(ctx context.Context, sb *Sandbox) error
	// Binary is the gofi binary from [Build].
	Binary string
	// Passphrase answers the prompt for the secrets passphrase, which gofi shows at start. gofi shows it when a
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

// Process is gofi running in a terminal in a sandbox. Its Close reports how gofi ended, with the
// gofi log, and looks for leaked credentials. Then it removes the sandbox.
type Process struct {
	*terminal.Term

	// sandbox is gofi's isolated home.
	sandbox *Sandbox
	// closeErr is the result of Close.
	closeErr error
	// passphrase is the secrets file's passphrase, which Close looks for in the sandbox's files
	// with the fakes' credentials.
	passphrase string
	// closeOnce makes Close run once.
	closeOnce sync.Once
	// keep leaves the sandbox on disk after Close.
	keep bool
}

// passphrasePrompt is what gofi asks before it unlocks the secrets file.
const passphrasePrompt = "Secrets passphrase:"

// Launch creates a sandbox and runs [Options.Setup] in it. Then it starts gofi in a terminal of
// the size the options give. It returns once gofi shows its TUI in the alternate screen or once
// gofi exits first. In the alternate screen, the terminal delivers a key press to gofi as a key
// rather than a signal. gofi runs until [Process.Close], whatever happens to the context.
//
// Parameters:
//   - ctx: bounds the setup, the passphrase prompt and the wait for the TUI.
//   - opts: the binary, the setup and the terminal size.
//
// Returns:
//   - *Process: the running gofi, which the caller closes.
//   - error: the sandbox, setup or start failure, or a TUI that never showed.
func Launch(ctx context.Context, opts *Options) (*Process, error) {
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

	process, err := spawn(ctx, sb, opts)
	if err != nil {
		return nil, errors.Join(err, sb.Remove())
	}

	if opts.Passphrase != "" {
		_, err = process.Answer(ctx, passphrasePrompt, opts.Passphrase)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("unlock the secrets file: %w", err), process.Close())
		}
	}

	err = process.Ready(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start gofi: %w", err), process.Close())
	}

	return process, nil
}

// LaunchIn runs gofi in a new pseudo-terminal in the caller's sandbox, such as one where
// gofi serve runs. It waits until the TUI shows. Close leaves the sandbox as it is.
//
// Parameters:
//   - ctx: bounds the start, and is the parent of gofi's context.
//   - sb: the sandbox.
//   - opts: the arguments and the terminal size. Setup, Binary and Keep are not used.
//
// Returns:
//   - *Process: the running gofi, which the caller closes.
//   - error: the start failure, or a TUI that never showed.
func LaunchIn(ctx context.Context, sb *Sandbox, opts *Options) (*Process, error) {
	kept := *opts

	kept.Keep = true

	process, err := spawn(ctx, sb, &kept)
	if err != nil {
		return nil, err
	}

	err = process.Ready(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start gofi: %w", err), process.Close())
	}

	return process, nil
}

// Close quits gofi and reports how it ended, with the end of the gofi log on a failure.
//
// Then it looks in every file of the sandbox for the credentials of the fakes and for the secrets
// file's passphrase. Last, it removes the sandbox unless [Options.Keep] is set. Close is safe to
// call more than once.
//
// Returns:
//   - error: how gofi ended, as [terminal.Term.Close] reports it, with the log. A leak gives a
//     failure that lists each file with the credential found in it.
func (p *Process) Close() error {
	p.closeOnce.Do(func() {
		err := p.Term.Close()
		if err != nil {
			err = fmt.Errorf("%w%s", err, p.sandbox.LogReport())
		}

		err = errors.Join(err, p.sandbox.checkLeaks(p.passphrase))

		if !p.keep {
			err = errors.Join(err, p.sandbox.Remove())
		}

		p.closeErr = err
	})

	return p.closeErr
}

// Sandbox returns gofi's isolated home.
//
// Returns:
//   - *Sandbox: the sandbox.
func (p *Process) Sandbox() *Sandbox {
	return p.sandbox
}

// spawn starts gofi in a new terminal in the sandbox.
//
// Parameters:
//   - ctx: the parent of gofi's context, whose cancellation gofi does not see.
//   - sb: the sandbox.
//   - opts: the arguments and the terminal size.
//
// Returns:
//   - *Process: the running gofi.
//   - error: the start failure.
func spawn(ctx context.Context, sb *Sandbox, opts *Options) (*Process, error) {
	term, err := terminal.Spawn(ctx, &terminal.Spec{
		Binary: sb.Binary, Dir: sb.Home, Args: opts.Args, Env: sb.Env(), Width: opts.Width, Height: opts.Height,
	})
	if err != nil {
		return nil, fmt.Errorf("spawn gofi: %w", err)
	}

	return &Process{
		Term: term, sandbox: sb, closeErr: nil, passphrase: opts.Passphrase, closeOnce: sync.Once{}, keep: opts.Keep,
	}, nil
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Options configures a gofi run in a [Sandbox].
type Options struct {
	// Setup prepares the sandbox [Start] creates, before gofi starts in it, or is nil.
	Setup func(ctx context.Context, sb *Sandbox) error
	// Binary is the gofi binary from [Build], for the sandbox [Start] creates.
	Binary string
	// Passphrase answers the prompt for the secrets passphrase, which gofi shows at start when a music server
	// was added or a scrobbling service linked with the file backend. Empty means gofi asks nothing.
	Passphrase string
	// Args are the arguments after gofi.
	Args []string
	// Env holds KEY=value variables that override the defaults of the sandbox [Start] creates.
	Env []string
	// Width is the terminal width in cells. Zero means 80.
	Width int
	// Height is the terminal height in cells. Zero means 24.
	Height int
}

// Process is gofi running in a terminal in a sandbox. Its Close reports how gofi ended, with the
// gofi log, and the credentials gofi showed.
type Process struct {
	*terminal.Term

	// sandbox is gofi's isolated home.
	sandbox *Sandbox
}

// SecretsPrompt is what gofi asks before it unlocks the secrets file.
const SecretsPrompt = "Secrets passphrase:"

// Launch starts gofi in the sandbox, in a new terminal of the size the options give.
//
// It returns once gofi shows its TUI in the alternate screen or once gofi exits first. In the
// alternate screen, the terminal delivers a key press to gofi as a key rather than a signal. gofi
// runs until [Process.Close], whatever happens to the context.
//
// Parameters:
//   - ctx: bounds the passphrase prompt and the wait for the TUI.
//   - sb: the sandbox, in which another gofi, such as gofi serve, can run.
//   - opts: the passphrase, the arguments, and the terminal size.
//
// Returns:
//   - *Process: the running gofi, which the caller closes before the sandbox.
//   - error: the start failure, or a TUI that never showed.
func Launch(ctx context.Context, sb *Sandbox, opts *Options) (*Process, error) {
	term, err := terminal.Spawn(ctx, &terminal.Spec{
		Binary: sb.Binary, Dir: sb.Home, Args: opts.Args, Env: sb.Env(), Width: opts.Width, Height: opts.Height,
	})
	if err != nil {
		return nil, fmt.Errorf("spawn gofi: %w", err)
	}

	process := &Process{Term: term, sandbox: sb}

	if opts.Passphrase != "" {
		_, err = process.Answer(ctx, SecretsPrompt, opts.Passphrase)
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

// Answer waits for a passphrase prompt and types the passphrase, as [terminal.Term.Answer] does.
// [Process.Close] and [Sandbox.CheckLeaks] then look for the passphrase too.
//
// Parameters:
//   - ctx: bounds the wait for the prompt.
//   - prompt: the prompt text.
//   - passphrase: the answer.
//
// Returns:
//   - string: how the terminal took input as the passphrase was typed.
//   - error: the wait or write failure.
func (p *Process) Answer(ctx context.Context, prompt, passphrase string) (string, error) {
	p.sandbox.passphrases[passphrase] = struct{}{}

	return p.Term.Answer(ctx, prompt, passphrase) //nolint:wrapcheck // Answer names what failed.
}

// Close quits gofi and looks for credentials in everything gofi wrote to the terminal. It leaves the
// sandbox as it is, and is safe to call more than once.
//
// Returns:
//   - error: how gofi ended, with the end of the gofi log, joined with the credentials gofi showed. It is
//     nil for a clean exit that showed none.
func (p *Process) Close() error {
	err := p.Term.Close()
	if err != nil {
		err = fmt.Errorf("%w%s", err, p.sandbox.LogReport())
	}

	output := p.Output()

	shown := slices.DeleteFunc(p.sandbox.credentials(), func(credential string) bool {
		return !strings.Contains(output, credential)
	})
	if len(shown) > 0 {
		err = errors.Join(err, fmt.Errorf("%w: the terminal shows %s", errLeak, strings.Join(shown, ", ")))
	}

	return err
}

// Sandbox returns gofi's isolated home.
//
// Returns:
//   - *Sandbox: the sandbox.
func (p *Process) Sandbox() *Sandbox {
	return p.sandbox
}

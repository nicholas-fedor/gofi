// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// secretsPrompt asks for the secrets file's passphrase on the terminal, which the TUI hands over
// while it runs, with the prompts gofi asks at start and in gofi auth init, and keeps
// credentials in the file once it opens. A passphrase that does not open the file, an empty
// one, or a repeat that differs is asked again, up to promptAttempts times. The passphrase goes
// only to the file's store.
type secretsPrompt struct {
	// ctx bounds the prompts, since tea.Exec runs the prompt without a context of its own.
	ctx context.Context //nolint:containedctx // tea.Exec's commands take no context.
	// keep creates or unlocks the file with the passphrase ask asks for.
	keep func(ctx context.Context, ask secrets.Asker) error
	// in is the terminal's input.
	in io.Reader
	// out is where the prompts and their failures go.
	out io.Writer
}

// promptAttempts is how many times the prompt asks before it gives up.
const promptAttempts = 3

var _ tea.ExecCommand = (*secretsPrompt)(nil)

// newSecretsPrompt returns the prompt, asking on the process's own terminal until the TUI hands
// it over.
//
// Parameters:
//   - ctx: bounds the prompts.
//   - keep: creates or unlocks the file with the passphrase it is given a way to ask for.
//
// Returns:
//   - *secretsPrompt: the prompt.
func newSecretsPrompt(ctx context.Context, keep func(ctx context.Context, ask secrets.Asker) error) *secretsPrompt {
	return &secretsPrompt{ctx: ctx, keep: keep, in: os.Stdin, out: os.Stderr}
}

// Run asks for the passphrase until the file opens, a failure other than the passphrase's
// ends the prompt, the prompt's context ends, or the attempts run out. Each failure of the
// passphrase is named on the terminal before the next attempt.
//
// Returns:
//   - error: the last failure, the context's end, or nil once the file opened.
func (p *secretsPrompt) Run() error {
	in, ok := p.in.(*os.File)
	if !ok {
		in = os.Stdin
	}

	ask := secrets.TerminalAsker(in, p.out)

	var err error

	for range promptAttempts {
		// A ctrl+c while the terminal is handed over ends gofi, so no attempt follows it.
		if p.ctx.Err() != nil {
			return fmt.Errorf("ask for passphrase: %w", p.ctx.Err())
		}

		err = p.keep(p.ctx, ask)

		reason := passphraseFailure(err)
		if reason == nil {
			return err
		}

		_, _ = fmt.Fprintf(p.out, "gofi: %v\n", reason)
	}

	return err
}

// SetStderr sends the prompts to w, the terminal's error output, as gofi's prompt at start
// does.
//
// Parameters:
//   - w: the writer.
func (p *secretsPrompt) SetStderr(w io.Writer) {
	p.out = w
}

// SetStdin reads the answers from r, the terminal the TUI hands over.
//
// Parameters:
//   - r: the reader.
func (p *secretsPrompt) SetStdin(r io.Reader) {
	p.in = r
}

// SetStdout ignores the terminal's output, since the prompts go to its error output.
func (p *secretsPrompt) SetStdout(io.Writer) {}

// passphraseFailure returns what is wrong with a passphrase the file refused.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: [session.ErrPassphraseMismatch], [secrets.ErrWrongPassphrase] or
//     [secrets.ErrEmptyPassphrase], or nil for nil or any other failure.
func passphraseFailure(err error) error {
	for _, reason := range []error{
		session.ErrPassphraseMismatch, secrets.ErrWrongPassphrase, secrets.ErrEmptyPassphrase,
	} {
		if errors.Is(err, reason) {
			return reason
		}
	}

	return nil
}

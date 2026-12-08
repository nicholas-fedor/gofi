// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// passphrasePrompt asks for the secrets file's passphrase on the terminal the TUI hands over while
// it runs. It asks with the prompts gofi asks at start and in gofi auth init. Once the file opens,
// it keeps credentials in the file. The prompt asks again after a passphrase that does not open the
// file, an empty one or a repeat that differs, up to 3 times in all. The passphrase goes only to
// the file's store.
type passphrasePrompt struct {
	// ctx bounds the prompts, since the TUI runs the prompt without a context of its own.
	ctx context.Context //nolint:containedctx // The TUI's commands take no context.
	// keep creates or unlocks the file with the passphrase its asker prompts for.
	keep func(ctx context.Context, ask secrets.Asker) error
	// in is the terminal's input.
	in io.Reader
	// out is where the prompts and their failures go.
	out io.Writer
}

// promptAttempts is how many times the prompt asks before it gives up.
const promptAttempts = 3

// newPassphrasePrompt returns the prompt, asking on the process's own terminal until the TUI
// hands it over.
//
// Parameters:
//   - ctx: bounds the prompts.
//   - keep: creates or unlocks the file with the passphrase its asker prompts for.
//
// Returns:
//   - *passphrasePrompt: the prompt.
func newPassphrasePrompt(
	ctx context.Context, keep func(ctx context.Context, ask secrets.Asker) error,
) *passphrasePrompt {
	return &passphrasePrompt{ctx: ctx, keep: keep, in: os.Stdin, out: os.Stderr}
}

// Run asks for the passphrase until the file opens or the attempts run out. A failure other than
// the passphrase's ends the prompt, and so does the end of the prompt's context. Each failure of
// the passphrase is named on the terminal before the next attempt.
//
// Returns:
//   - error: the last failure, the context's end, or nil once the file opened.
func (p *passphrasePrompt) Run() error {
	// The terminal the TUI hands over is a file or reads one. Any other reader has no terminal.
	in, ok := p.in.(secrets.AnswerInput)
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

		reason := secrets.PassphraseFailure(err)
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
func (p *passphrasePrompt) SetStderr(w io.Writer) {
	p.out = w
}

// SetStdin reads the answers from r, the terminal the TUI hands over.
//
// Parameters:
//   - r: the reader.
func (p *passphrasePrompt) SetStdin(r io.Reader) {
	p.in = r
}

// SetStdout ignores the terminal's output, since the prompts go to its error output.
func (p *passphrasePrompt) SetStdout(io.Writer) {}

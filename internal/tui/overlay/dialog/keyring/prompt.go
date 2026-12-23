// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/prompt"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// promptAttempts is how many times gofi asks for the passphrase before it gives up.
const promptAttempts = 3

// askPassphrase asks for the secrets file's passphrase on a terminal until the file opens, up to 3
// times.
//
// It asks with the prompts gofi asks at start and in gofi auth init. It asks again after a passphrase
// that does not open the file, an empty one, or a repeat that differs, and names each of those on the
// terminal. Any other failure ends it. The passphrase goes only to the file's store.
//
// Parameters:
//   - ctx: ends the wait for an answer.
//   - keep: creates or unlocks the file with the passphrase its asker prompts for.
//   - in: the terminal's input.
//   - out: the terminal's output.
//
// Returns:
//   - error: the last failure, ctx's end, or nil once the file opened.
func askPassphrase(
	ctx context.Context, keep func(ctx context.Context, ask secrets.Asker) error, in prompt.Input, out io.Writer,
) error {
	ask := secrets.TerminalAsker(in, out)

	var err error

	for range promptAttempts {
		err = keep(ctx, ask)

		reason := secrets.PassphraseFailure(err)
		if reason == nil {
			return err
		}

		_, _ = fmt.Fprintf(out, "gofi: %v\n", reason)
	}

	return err
}

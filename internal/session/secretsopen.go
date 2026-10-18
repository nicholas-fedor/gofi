// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"os"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// KeepSecretsInFile keeps credentials in the encrypted secrets file from now on, as
// [Session.UseSecretsFile] does with the file's default encryption, for the No keyring
// available dialog while the TUI runs.
//
// Parameters:
//   - ctx: bounds the prompts and the settings write.
//   - ask: asks for the passphrase.
//
// Returns:
//   - secrets.Store: the file's store, unlocked.
//   - error: the failure [Session.UseSecretsFile] returns.
//
//nolint:ireturn // Callers hold any store the settings name.
func (s *Session) KeepSecretsInFile(ctx context.Context, ask secrets.Asker) (secrets.Store, error) {
	return s.UseSecretsFile(ctx, ask, secrets.FileOptions{WorkFactor: 0})
}

// SecretsOnTerminal opens the credential store the settings name, as [Session.Secrets] does,
// asking for the secrets file's passphrase on the terminal. It runs before the TUI takes the
// terminal.
//
// Parameters:
//   - ctx: bounds the settings read, the prompt and the check.
//
// Returns:
//   - secrets.Store: the store.
//   - error: the failure [Session.Secrets] returns.
//
//nolint:ireturn // The backend is chosen at run time.
func (s *Session) SecretsOnTerminal(ctx context.Context) (secrets.Store, error) {
	return s.Secrets(ctx, secrets.TerminalAsker(os.Stdin, os.Stderr))
}

// SecretsWithoutPrompt opens the credential store the settings name without asking for
// anything, for the sources and flows that open it while the TUI holds the terminal. The
// secrets file, which needs its passphrase, fails closed with [secrets.ErrLocked] then.
//
// Parameters:
//   - ctx: bounds the settings read and the check.
//
// Returns:
//   - secrets.Store: the store.
//   - error: [secrets.ErrLocked], or the failure [Session.Secrets] returns.
//
//nolint:ireturn // The backend is chosen at run time.
func (s *Session) SecretsWithoutPrompt(ctx context.Context) (secrets.Store, error) {
	locked := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) { return secrets.Secret{}, secrets.ErrLocked }
	}

	return s.Secrets(ctx, locked)
}

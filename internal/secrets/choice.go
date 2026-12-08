// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// Choice is where the user chose to keep credentials, as gofi's settings record it.
type Choice interface {
	// Backend returns the chosen backend, [BackendKeyring] or [BackendFile].
	Backend(ctx context.Context) (string, error)
	// SetBackend records backend as the choice.
	SetBackend(ctx context.Context, backend string) error
}

// Opener opens the store the user chose and checks that it can be used.
type Opener func(ctx context.Context) (Store, error)

// passphraseLabel asks for the passphrase of the secrets file there is.
const passphraseLabel = "Secrets passphrase: "

// ErrUnknownBackend is returned for a secrets backend other than keyring or file.
var ErrUnknownBackend = errors.New("unknown secrets backend")

// OpenChosen opens the store choice names and checks that it can be used. The file store
// requests its passphrase through the asker.
//
// Parameters:
//   - ctx: bounds the read of the choice and the check.
//   - choice: where the user keeps credentials.
//   - path: the secrets file.
//   - ask: asks for the secrets file's passphrase.
//
// Returns:
//   - Store: the open store.
//   - error: [ErrUnavailable] when the keyring cannot be reached, [ErrNoFile] for a missing
//     secrets file, the failure of a wrong passphrase, or the failure to read the choice.
//
//nolint:ireturn // The backend is chosen at run time.
func OpenChosen(ctx context.Context, choice Choice, path string, ask Asker) (Store, error) {
	backend, err := choice.Backend(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	creds, err := openBackend(backend, path, ask(passphraseLabel))
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	err = creds.Check(ctx)
	if err != nil {
		return nil, fmt.Errorf("open secrets: %w", err)
	}

	return creds, nil
}

// Terminal returns an opener of the store choice names that asks for the secrets file's
// passphrase on the terminal, for gofi before the TUI takes the terminal. It reads the choice
// each time it opens.
//
// Parameters:
//   - choice: where the user keeps credentials.
//   - path: the secrets file.
//   - in: the terminal's input.
//   - out: where the prompt goes.
//
// Returns:
//   - Opener: the opener.
func Terminal(choice Choice, path string, in *os.File, out io.Writer) Opener {
	return func(ctx context.Context) (Store, error) {
		return OpenChosen(ctx, choice, path, TerminalAsker(in, out))
	}
}

// Locked returns an opener of the chosen store that never prompts the user. It is for the
// sources and flows that open the store while the TUI is using the terminal. The secrets file,
// which needs its passphrase, fails closed with [ErrLocked] then. It reads the choice each time
// it opens.
//
// Parameters:
//   - choice: where the user keeps credentials.
//   - path: the secrets file.
//
// Returns:
//   - Opener: the opener.
func Locked(choice Choice, path string) Opener {
	locked := func(string) Prompter {
		return func(context.Context) (Secret, error) { return Secret{}, ErrLocked }
	}

	return func(ctx context.Context) (Store, error) {
		return OpenChosen(ctx, choice, path, locked)
	}
}

// openBackend returns the store the user chose. It never picks another backend on its own.
//
// Parameters:
//   - backend: [BackendKeyring] or [BackendFile].
//   - path: the secrets file, used by the file backend.
//   - ask: asks for the file's passphrase on first use.
//
// Returns:
//   - Store: the store.
//   - error: [ErrUnknownBackend].
//
//nolint:ireturn // The backend is chosen at run time.
func openBackend(backend, path string, ask Prompter) (Store, error) {
	switch backend {
	case BackendKeyring:
		return NewKeyring(DefaultTimeout), nil
	case BackendFile:
		return newFile(path, ask, FileOptions{WorkFactor: 0}), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownBackend, backend)
	}
}

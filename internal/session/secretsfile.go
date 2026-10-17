// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// The secrets file's prompts, and the setting that names where credentials are kept.
const (
	// passphraseLabel asks for the passphrase of the secrets file there is.
	passphraseLabel = "Secrets passphrase: "
	// newPassphraseLabel asks for the passphrase of a new secrets file.
	newPassphraseLabel = "New passphrase: "
	// repeatPassphraseLabel asks for the new passphrase again.
	repeatPassphraseLabel = "Repeat passphrase: "
	// backendKey names where credentials are kept.
	backendKey = "secrets.backend"
)

// ErrPassphraseMismatch is returned when the new passphrase and its repeat differ.
var ErrPassphraseMismatch = errors.New("the passphrases do not match")

// CreateSecretsFile creates the encrypted secrets file, asking for its new passphrase twice.
// It leaves the secrets.backend setting as it is.
//
// Parameters:
//   - ctx: bounds the prompts.
//   - ask: asks for the passphrase.
//   - opts: the file's encryption options.
//
// Returns:
//   - *secrets.File: the new file's store, unlocked with the passphrase.
//   - error: [ErrPassphraseMismatch], a failure wrapping [secrets.ErrFileExists] or
//     [secrets.ErrEmptyPassphrase], or the prompt or write failure.
func (s *Session) CreateSecretsFile(ctx context.Context, ask secrets.Asker, opts secrets.FileOptions) (
	*secrets.File, error,
) {
	first, err := ask(newPassphraseLabel)(ctx)
	if err != nil {
		return nil, fmt.Errorf("ask for passphrase: %w", err)
	}

	second, err := ask(repeatPassphraseLabel)(ctx)
	if err != nil {
		return nil, fmt.Errorf("ask for passphrase: %w", err)
	}

	if first.Reveal() != second.Reveal() {
		return nil, ErrPassphraseMismatch
	}

	path := s.Dirs.SecretsFile()

	err = secrets.CreateFile(path, first, opts)
	if err != nil {
		return nil, fmt.Errorf("create secrets file: %w", err)
	}

	return secrets.NewFile(path, func(context.Context) (secrets.Secret, error) { return first, nil }, opts), nil
}

// UseSecretsFile keeps credentials in the encrypted secrets file from now on, as the user chose
// it: it creates the file, asking for a new passphrase twice, when there is none, or else asks
// for the passphrase of the file there is, then saves the choice in secrets.backend.
//
// Parameters:
//   - ctx: bounds the prompts and the settings write.
//   - ask: asks for the passphrase.
//   - opts: the file's encryption options.
//
// Returns:
//   - secrets.Store: the file's store, unlocked.
//   - error: [ErrPassphraseMismatch], a failure wrapping [secrets.ErrWrongPassphrase] or
//     [secrets.ErrEmptyPassphrase], or the prompt, file or settings failure.
//
//nolint:ireturn // Callers hold any store the settings name.
func (s *Session) UseSecretsFile(ctx context.Context, ask secrets.Asker, opts secrets.FileOptions) (
	secrets.Store, error,
) {
	_, err := os.Lstat(s.Dirs.SecretsFile())

	var store *secrets.File

	switch {
	case errors.Is(err, fs.ErrNotExist):
		store, err = s.CreateSecretsFile(ctx, ask, opts)
	case err != nil:
		return nil, fmt.Errorf("check secrets file: %w", err)
	default:
		store = secrets.NewFile(s.Dirs.SecretsFile(), ask(passphraseLabel), opts)
		err = store.Check(ctx)
	}

	if err != nil {
		return nil, fmt.Errorf("use secrets file: %w", err)
	}

	_, err = s.Settings.Set(ctx, backendKey, []string{secrets.BackendFile})
	if err != nil {
		return nil, fmt.Errorf("save secrets backend: %w", err)
	}

	return store, nil
}

// PassphraseFailure returns what is wrong with a passphrase the secrets file refused.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: [ErrPassphraseMismatch], [secrets.ErrWrongPassphrase] or
//     [secrets.ErrEmptyPassphrase], or nil for nil or any other failure.
func PassphraseFailure(err error) error {
	for _, reason := range []error{ErrPassphraseMismatch, secrets.ErrWrongPassphrase, secrets.ErrEmptyPassphrase} {
		if errors.Is(err, reason) {
			return reason
		}
	}

	return nil
}

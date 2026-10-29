// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// The prompts for a new secrets file's passphrase.
const (
	// newPassphraseLabel asks for the passphrase of a new secrets file.
	newPassphraseLabel = "New passphrase: "
	// repeatPassphraseLabel asks for the new passphrase again.
	repeatPassphraseLabel = "Repeat passphrase: "
)

// ErrPassphraseMismatch is returned when the new passphrase and its repeat differ.
var ErrPassphraseMismatch = errors.New("the passphrases do not match")

// CreateFileAsking creates the encrypted secrets file, asking for its new passphrase twice. It
// leaves the user's choice of backend as it is.
//
// Parameters:
//   - ctx: bounds the prompts.
//   - path: the secrets file.
//   - ask: asks for the passphrase and its repeat.
//   - opts: the file's encryption.
//
// Returns:
//   - *File: the file's store, which holds the passphrase and asks nothing more.
//   - error: [ErrPassphraseMismatch], [ErrFileExists], [ErrEmptyPassphrase], or the prompt or
//     write failure.
func CreateFileAsking(ctx context.Context, path string, ask Asker, opts FileOptions) (*File, error) {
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

	err = CreateFile(path, first, opts)
	if err != nil {
		return nil, fmt.Errorf("create secrets file: %w", err)
	}

	return NewFile(path, func(context.Context) (Secret, error) { return first, nil }, opts), nil
}

// SwitchToFile keeps credentials in the encrypted secrets file from now on, as the user chose it.
// When there is no file, it creates one, asking for a new passphrase twice. Otherwise it asks for
// the passphrase of the file there is. Then it records the choice.
//
// Parameters:
//   - ctx: bounds the prompts, the check and the record of the choice.
//   - choice: where the user keeps credentials.
//   - path: the secrets file.
//   - ask: asks for the passphrase.
//   - opts: the encryption of a new file.
//
// Returns:
//   - *File: the file's store.
//   - error: [ErrPassphraseMismatch], [ErrWrongPassphrase], [ErrEmptyPassphrase], or the
//     prompt, file or choice failure.
func SwitchToFile(ctx context.Context, choice Choice, path string, ask Asker, opts FileOptions) (*File, error) {
	_, err := os.Lstat(path)

	var store *File

	switch {
	case errors.Is(err, fs.ErrNotExist):
		store, err = CreateFileAsking(ctx, path, ask, opts)
	case err != nil:
		return nil, fmt.Errorf("check secrets file: %w", err)
	default:
		store = NewFile(path, ask(passphraseLabel), opts)
		err = store.Check(ctx)
	}

	if err != nil {
		return nil, fmt.Errorf("use secrets file: %w", err)
	}

	err = choice.SetBackend(ctx, BackendFile)
	if err != nil {
		return nil, fmt.Errorf("save secrets backend: %w", err)
	}

	return store, nil
}

// KeepInFile returns what switches to the secrets file with its default encryption, as a [Holder]
// takes it. The No keyring available dialog uses it while the TUI runs.
//
// Parameters:
//   - choice: where the user keeps credentials.
//   - path: the secrets file.
//
// Returns:
//   - func(context.Context, Asker) (Store, error): switches to the file, as [SwitchToFile] does.
func KeepInFile(choice Choice, path string) func(ctx context.Context, ask Asker) (Store, error) {
	return func(ctx context.Context, ask Asker) (Store, error) {
		return SwitchToFile(ctx, choice, path, ask, FileOptions{WorkFactor: 0})
	}
}

// PassphraseFailure returns what is wrong with a passphrase the secrets file refused.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: [ErrPassphraseMismatch], [ErrWrongPassphrase] or [ErrEmptyPassphrase], or nil for
//     nil or any other failure.
func PassphraseFailure(err error) error {
	for _, reason := range []error{ErrPassphraseMismatch, ErrWrongPassphrase, ErrEmptyPassphrase} {
		if errors.Is(err, reason) {
			return reason
		}
	}

	return nil
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secretstest

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// fileChoice is a choice of the secrets file as the backend.
type fileChoice struct{}

// passphrase is the passphrase of the secrets file [WrongPassphrase] creates.
const passphrase = "correct horse"

var _ secrets.Choice = fileChoice{}

// WrongPassphrase returns the failure of a secrets file opened with a passphrase other than its
// own. It creates the file in the test's temporary directory with the cheapest encryption.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - error: the failure, which [secrets.PassphraseFailure] names.
func WrongPassphrase(t *testing.T) error {
	t.Helper()

	path := filepath.Join(t.TempDir(), "secrets.age")

	_, err := secrets.CreateFileAsking(t.Context(), path, answering(passphrase, passphrase),
		secrets.FileOptions{WorkFactor: 1})
	if err != nil {
		t.Fatalf("create the secrets file: %v", err)
	}

	_, err = secrets.OpenChosen(t.Context(), fileChoice{}, path, answering("wrong "+passphrase))
	if err == nil {
		t.Fatal("the secrets file opened with another passphrase")
	}

	return fmt.Errorf("open with another passphrase: %w", err)
}

// Backend returns the secrets file's backend.
//
// Returns:
//   - string: [secrets.BackendFile].
//   - error: nil.
func (fileChoice) Backend(context.Context) (string, error) {
	return secrets.BackendFile, nil
}

// SetBackend records nothing, since the choice stays the secrets file.
//
// Returns:
//   - error: nil.
func (fileChoice) SetBackend(context.Context, string) error {
	return nil
}

// answering returns an asker that gives the answers in order and then empty ones.
//
// Parameters:
//   - answers: the answers.
//
// Returns:
//   - secrets.Asker: the asker.
func answering(answers ...string) secrets.Asker {
	next := 0

	return func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			if next >= len(answers) {
				return secrets.Secret{}, nil
			}

			next++

			return secrets.New(answers[next-1]), nil
		}
	}
}

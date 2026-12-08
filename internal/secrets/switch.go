// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/term"
)

// Asker returns a prompter for one question, such as "Passphrase: ".
type Asker func(label string) Prompter

// AnswerInput is where a [TerminalAsker] reads its answers: a file, or a reader in front of one.
type AnswerInput interface {
	io.Reader
	// Fd returns the descriptor of the file behind the input, which says whether it is a terminal.
	//
	// Returns:
	//   - uintptr: the descriptor.
	Fd() uintptr
}

// The prompts for a new secrets file's passphrase.
const (
	// newPassphraseLabel asks for the passphrase of a new secrets file.
	newPassphraseLabel = "New passphrase: "
	// repeatPassphraseLabel asks for the new passphrase again.
	repeatPassphraseLabel = "Repeat passphrase: "
)

// ErrPassphraseMismatch is returned when the new passphrase and its repeat differ.
var ErrPassphraseMismatch = errors.New("the passphrases do not match")

// errNoAnswer is returned when the input ends before an answer.
var errNoAnswer = errors.New("no answer")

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
//   - *File: the file's store, which keeps the passphrase and does not prompt for it again.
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

	err = createFile(path, first, opts)
	if err != nil {
		return nil, fmt.Errorf("create secrets file: %w", err)
	}

	return newFile(path, func(context.Context) (Secret, error) { return first, nil }, opts), nil
}

// switchToFile keeps credentials in the encrypted secrets file from now on, as the user chose it.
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
//   - error: [ErrPassphraseMismatch], the failure of a wrong passphrase, [ErrEmptyPassphrase], or
//     the prompt, file or choice failure.
func switchToFile(ctx context.Context, choice Choice, path string, ask Asker, opts FileOptions) (*File, error) {
	_, err := os.Lstat(path)

	var store *File

	switch {
	case errors.Is(err, fs.ErrNotExist):
		store, err = CreateFileAsking(ctx, path, ask, opts)
	case err != nil:
		return nil, fmt.Errorf("check secrets file: %w", err)
	default:
		store = newFile(path, ask(passphraseLabel), opts)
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
//   - func(context.Context, Asker) (Store, error): creates or unlocks the file and records the choice.
func KeepInFile(choice Choice, path string) func(ctx context.Context, ask Asker) (Store, error) {
	return func(ctx context.Context, ask Asker) (Store, error) {
		return switchToFile(ctx, choice, path, ask, FileOptions{WorkFactor: 0})
	}
}

// PassphraseFailure returns what is wrong with a passphrase the secrets file refused.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: [ErrPassphraseMismatch], the failure of a wrong passphrase or [ErrEmptyPassphrase], or
//     nil for nil or any other failure.
func PassphraseFailure(err error) error {
	for _, reason := range []error{ErrPassphraseMismatch, errWrongPassphrase, ErrEmptyPassphrase} {
		if errors.Is(err, reason) {
			return reason
		}
	}

	return nil
}

// TerminalAsker asks on the terminal without echo. When in is not a terminal, it reads one line per
// question, so scripts can pipe answers in.
//
// Parameters:
//   - in: where answers come from, such as standard input.
//   - out: where the questions go, such as standard error.
//
// Returns:
//   - Asker: the asker.
func TerminalAsker(in AnswerInput, out io.Writer) Asker {
	lines := bufio.NewReader(in)

	return func(label string) Prompter {
		return func(context.Context) (Secret, error) {
			_, err := io.WriteString(out, label)
			if err != nil {
				return Secret{}, fmt.Errorf("ask: %w", err)
			}

			if term.IsTerminal(int(in.Fd())) {
				answer, readErr := term.ReadPassword(int(in.Fd()))

				_, _ = io.WriteString(out, "\n") //nolint:errcheck // The newline only tidies the terminal.

				if readErr != nil {
					return Secret{}, fmt.Errorf("read answer: %w", readErr)
				}

				return New(string(answer)), nil
			}

			return readLine(lines)
		}
	}
}

// readLine reads one answer from piped input.
//
// Parameters:
//   - lines: the input.
//
// Returns:
//   - Secret: the line without its line ending.
//   - error: a no-answer failure when the input ends before an answer, or the read failure.
func readLine(lines *bufio.Reader) (Secret, error) {
	line, err := lines.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return Secret{}, fmt.Errorf("read answer: %w", err)
	}

	if line == "" && errors.Is(err, io.EOF) {
		return Secret{}, errNoAnswer
	}

	return New(strings.TrimRight(line, "\r\n")), nil
}

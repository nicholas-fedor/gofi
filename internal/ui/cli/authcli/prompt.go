// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package authcli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Asker returns a prompter for one question, such as "Passphrase: ".
type Asker func(label string) secrets.Prompter

// errNoAnswer is returned when the input ends before an answer.
var errNoAnswer = errors.New("no answer")

// TerminalAsker asks on the terminal without echo, or reads one line per question when in is
// not a terminal, so scripts can pipe answers in.
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//
// Returns:
//   - Asker: the asker.
func TerminalAsker(in *os.File, out io.Writer) Asker {
	lines := bufio.NewReader(in)

	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			_, err := io.WriteString(out, label)
			if err != nil {
				return secrets.Secret{}, fmt.Errorf("ask: %w", err)
			}

			if term.IsTerminal(int(in.Fd())) {
				answer, readErr := term.ReadPassword(int(in.Fd()))

				_, _ = io.WriteString(out, "\n") //nolint:errcheck // The newline only tidies the terminal.

				if readErr != nil {
					return secrets.Secret{}, fmt.Errorf("read answer: %w", readErr)
				}

				return secrets.New(string(answer)), nil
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
//   - secrets.Secret: the line without its line ending.
//   - error: errNoAnswer at the end of the input, or the read failure.
func readLine(lines *bufio.Reader) (secrets.Secret, error) {
	line, err := lines.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return secrets.Secret{}, fmt.Errorf("read answer: %w", err)
	}

	if line == "" && errors.Is(err, io.EOF) {
		return secrets.Secret{}, errNoAnswer
	}

	return secrets.New(strings.TrimRight(line, "\r\n")), nil
}

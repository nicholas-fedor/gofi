// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Asker returns a prompter for one question, such as "Passphrase: ".
type Asker func(label string) Prompter

// errNoAnswer is returned when the input ends before an answer.
var errNoAnswer = errors.New("no answer")

// TerminalAsker asks on the terminal without echo. When in is not a terminal, it reads one line per
// question, so scripts can pipe answers in.
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//
// Returns:
//   - Asker: the asker.
func TerminalAsker(in *os.File, out io.Writer) Asker {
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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Func asks a yes or no question, and reports whether the answer is yes.
type Func func(question string) (bool, error)

// Yes answers yes to every question, for --yes.
//
// Parameters:
//   - _: the question, which goes unasked.
//
// Returns:
//   - bool: always true.
//   - error: always nil.
func Yes(string) (bool, error) {
	return true, nil
}

// Terminal asks on the terminal: the question goes to out and the answer, y or yes in any case,
// comes from in. Without a terminal on in, it refuses rather than read an answer a script did
// not mean to give.
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//   - refusal: the error without a terminal, which says to pass --yes.
//
// Returns:
//   - Func: the confirmation.
func Terminal(in *os.File, out io.Writer, refusal error) Func {
	return func(question string) (bool, error) {
		if !term.IsTerminal(int(in.Fd())) {
			return false, refusal
		}

		return Ask(in, out, question)
	}
}

// Ask writes a question and reads its answer.
//
// Parameters:
//   - in: where the answer comes from.
//   - out: where the question goes.
//   - question: the question.
//
// Returns:
//   - bool: whether the answer is y or yes, in any case.
//   - error: the write or read failure.
func Ask(in io.Reader, out io.Writer, question string) (bool, error) {
	_, err := io.WriteString(out, question)
	if err != nil {
		return false, fmt.Errorf("ask: %w", err)
	}

	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read answer: %w", err)
	}

	answer := strings.ToLower(strings.TrimSpace(line))

	return answer == "y" || answer == "yes", nil
}

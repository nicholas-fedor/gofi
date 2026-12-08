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

	"github.com/spf13/pflag"
	"golang.org/x/term"
)

// Func asks a yes-or-no question, and reports whether the answer is yes.
type Func func(question string) (bool, error)

// Flags holds --yes, which answers yes to every question a command that loses data asks.
type Flags struct {
	// Yes answers yes to every question.
	Yes bool
}

// answerYes answers yes to every question, for --yes.
//
// Parameters:
//   - _: the question, which is not asked.
//
// Returns:
//   - bool: always true.
//   - error: always nil.
func answerYes(string) (bool, error) {
	return true, nil
}

// terminal asks on the terminal: the question goes to out and the answer, y or yes in any case,
// comes from in. Without a terminal on in, it refuses rather than read an answer a script did
// not mean to give.
//
// Parameters:
//   - in: where answers come from, which is standard input for a command.
//   - out: where the questions go, which is standard error for a command.
//   - refusal: the error without a terminal, which says to pass --yes.
//
// Returns:
//   - Func: the confirmation.
func terminal(in *os.File, out io.Writer, refusal error) Func {
	return func(question string) (bool, error) {
		if !term.IsTerminal(int(in.Fd())) {
			return false, refusal
		}

		return ask(in, out, question)
	}
}

// ask writes a question and reads its answer.
//
// Parameters:
//   - in: where the answer comes from.
//   - out: where the question goes.
//   - question: the question.
//
// Returns:
//   - bool: whether the answer is y or yes, in any case.
//   - error: the write or read failure.
func ask(in io.Reader, out io.Writer, question string) (bool, error) {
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

// Bind registers --yes, with its shorthand -y.
//
// Parameters:
//   - flags: the command's flag set.
//   - action: what the command does without asking, such as Delete, which starts the flag's
//     help.
func (f *Flags) Bind(flags *pflag.FlagSet, action string) {
	// --yes, -y: Act without asking.
	flags.BoolVarP(&f.Yes, "yes", "y", false, action+" without asking")
}

// Func returns how the command confirms, which is yes to every question with --yes.
//
// Otherwise it asks on the terminal. Without a terminal on in, it refuses rather than read an
// answer.
//
// Parameters:
//   - in: where answers come from, which is standard input for a command.
//   - out: where the questions go, which is standard error for a command.
//   - refusal: the error without a terminal, which says to pass --yes.
//
// Returns:
//   - Func: the confirmation.
func (f *Flags) Func(in *os.File, out io.Writer, refusal error) Func {
	if f.Yes {
		return answerYes
	}

	return terminal(in, out, refusal)
}

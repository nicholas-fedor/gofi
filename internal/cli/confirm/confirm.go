// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// Func asks a yes-or-no question until its context ends, and reports whether the answer is yes.
type Func func(ctx context.Context, question string) (bool, error)

// Flags holds --yes. The flag answers yes to every question a command that loses data asks.
type Flags struct {
	// Yes answers yes to every question.
	Yes bool
}

// answerYes answers yes to every question, for --yes.
//
// Returns:
//   - bool: always true.
//   - error: always nil.
func answerYes(context.Context, string) (bool, error) {
	return true, nil
}

// terminal asks on the terminal, with the question on out, the answer from in, and y or yes in any
// case as a yes. Without a terminal on in, it refuses rather than read an answer a script did not
// mean to give.
//
// Parameters:
//   - in: where answers come from, which is standard input for a command.
//   - out: where the questions go, which is standard error for a command.
//   - refusal: the error without a terminal, which says to pass --yes.
//
// Returns:
//   - Func: the confirmation.
func terminal(in *os.File, out io.Writer, refusal error) Func {
	asked := prompt.New(in, out)

	return func(ctx context.Context, question string) (bool, error) {
		if !asked.OnTerminal() {
			return false, refusal
		}

		return ask(ctx, asked, question)
	}
}

// ask asks a question. No answer at all is a no.
//
// Parameters:
//   - ctx: ends the wait for the answer.
//   - asked: asks the question.
//   - question: the question.
//
// Returns:
//   - bool: whether the answer is y or yes, in any case.
//   - error: ctx's end, or the write or read failure.
func ask(ctx context.Context, asked *prompt.Prompt, question string) (bool, error) {
	answer, err := asked.Ask(ctx, question)
	if err != nil && !errors.Is(err, prompt.ErrNoAnswer) {
		return false, err //nolint:wrapcheck // The prompt says what failed.
	}

	answer = strings.ToLower(strings.TrimSpace(answer))

	return answer == "y" || answer == "yes", nil
}

// Bind registers --yes, with its shorthand -y.
//
// Parameters:
//   - flags: the command's flag set.
//   - action: what the command does without asking, such as Delete, which starts the flag's help.
func (f *Flags) Bind(flags *pflag.FlagSet, action string) {
	// --yes (-y) acts without asking.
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

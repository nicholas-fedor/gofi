// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"io"
	"os"

	"github.com/spf13/pflag"
)

// Flags holds --yes, which answers yes to every question a command that loses data asks.
type Flags struct {
	// Yes answers yes to every question.
	Yes bool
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

// Func returns how the command confirms: yes to every question with --yes, else on the terminal,
// as [Terminal] asks.
//
// Parameters:
//   - in: where answers come from, usually standard input.
//   - out: where the questions go, usually standard error.
//   - refusal: the error without a terminal, which says to pass --yes.
//
// Returns:
//   - Func: the confirmation.
func (f *Flags) Func(in *os.File, out io.Writer, refusal error) Func {
	if f.Yes {
		return Yes
	}

	return Terminal(in, out, refusal)
}

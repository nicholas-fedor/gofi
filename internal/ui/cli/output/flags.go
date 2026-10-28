// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"github.com/spf13/pflag"
)

// Flags holds --json, which has a command print its result as JSON.
type Flags struct {
	// JSON prints the result as JSON.
	JSON bool
}

// Bind registers --json.
//
// Parameters:
//   - flags: the command's flag set.
//   - usage: the flag's help, which says what the command prints as JSON.
func (f *Flags) Bind(flags *pflag.FlagSet, usage string) {
	// --json: Print the result as JSON.
	flags.BoolVarP(&f.JSON, "json", "", false, usage)
}

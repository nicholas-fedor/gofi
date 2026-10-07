// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"github.com/spf13/pflag"
)

// Flags contains the flags of the status command.
type Flags struct {
	// JSON prints the state as JSON.
	JSON bool
}

// Bind attaches the status flags to the provided flag set.
func (sf *Flags) Bind(flags *pflag.FlagSet) {
	// --json: Print the state as JSON.
	flags.BoolVarP(&sf.JSON, "json", "", false, "Print the state as JSON")
}

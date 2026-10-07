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
	// Follow keeps printing the state as it changes.
	Follow bool
}

// Bind attaches the status flags to the provided flag set.
func (sf *Flags) Bind(flags *pflag.FlagSet) {
	// --json: Print the state as JSON.
	flags.BoolVarP(&sf.JSON, "json", "", false, "Print the state as JSON")
	// --follow, -f: Keep printing the state as it changes.
	flags.BoolVarP(&sf.Follow, "follow", "f", false,
		"Keep printing the state as it changes, waiting for gofi when it is not running")
}

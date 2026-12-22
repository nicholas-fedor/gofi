// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
)

// Flags contains the flags of the status command.
type Flags struct {
	// Flags holds --json, which prints the state as JSON.
	output.Flags

	// Follow keeps printing the state as it changes.
	Follow bool
}

// Bind attaches the status flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set.
func (sf *Flags) Bind(flags *pflag.FlagSet) {
	// --json prints the state as JSON.
	sf.Flags.Bind(flags, "Print the state as JSON")
	// --follow (-f) keeps printing the state as it changes.
	flags.BoolVarP(&sf.Follow, "follow", "f", false,
		"Keep printing the state as it changes")
}

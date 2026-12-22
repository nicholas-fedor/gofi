// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
)

// Flags contains flags specific to the version command.
type Flags struct {
	// Flags holds --json, which outputs version information in JSON format.
	output.Flags

	// Verbose outputs multi-line detailed version information.
	Verbose bool
}

// Bind attaches version-specific flags to the provided flag set.
//
// Parameters:
//   - flags: the flag set.
func (vf *Flags) Bind(flags *pflag.FlagSet) {
	// --json prints the version details as JSON.
	vf.Flags.Bind(flags, "Print the version details as JSON")
	// --verbose (-v) prints the version details one per line.
	flags.BoolVarP(
		&vf.Verbose,
		"verbose",
		"v",
		false,
		"Print the version details one per line",
	)
}

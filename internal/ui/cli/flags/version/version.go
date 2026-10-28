// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// Flags contains flags specific to the version command.
type Flags struct {
	// Flags holds --json, which outputs version information in JSON format.
	output.Flags

	// Verbose outputs multi-line detailed version information.
	Verbose bool
}

// Bind attaches version-specific flags to the provided flag set.
func (vf *Flags) Bind(flags *pflag.FlagSet) {
	// --json: Output version information as JSON
	vf.Flags.Bind(flags, "Output version information in JSON format")
	// --verbose, -v: Output detailed version information.
	flags.BoolVarP(
		&vf.Verbose,
		"verbose",
		"v",
		false,
		"Output detailed version information",
	)
}

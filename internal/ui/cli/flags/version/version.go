// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package version defines CLI flags used by the version command.
package version

import (
	"github.com/spf13/pflag"
)

// VersionFlags contains flags specific to the version command.
type VersionFlags struct {
	// JSON outputs version information in JSON format.
	JSON bool
	// Verbose outputs multi-line detailed version information.
	Verbose bool
}

// Bind attaches version-specific flags to the provided flag set.
func (vf *VersionFlags) Bind(flags *pflag.FlagSet) {
	// --json: Output version information as JSON
	flags.BoolVarP(
		&vf.JSON,
		"json",
		"",
		false,
		"Output version information in JSON format",
	)
	// --verbose, -v: Output detailed version information
	flags.BoolVarP(
		&vf.Verbose,
		"verbose",
		"v",
		false,
		"Output detailed version information",
	)
}

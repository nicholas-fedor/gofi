// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package root defines the bootstrap flags shared by every command. They are the only options
// that live outside the database.
package root

import (
	"os"

	"github.com/spf13/pflag"
)

// DataDirEnv overrides the data directory when --data-dir is not given.
const DataDirEnv = "GOFI_DATA_DIR"

// RootFlags contains the persistent flags of the root command.
type RootFlags struct {
	// DataDir replaces the data directory when not empty.
	DataDir string
}

// Bind attaches the root flags to the provided persistent flag set.
func (rf *RootFlags) Bind(flags *pflag.FlagSet) {
	// --data-dir: Directory for the database and other data
	flags.StringVar(
		&rf.DataDir,
		"data-dir",
		os.Getenv(DataDirEnv),
		"Directory for the database and other data (env "+DataDirEnv+")",
	)
}

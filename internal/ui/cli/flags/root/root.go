// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package root defines the bootstrap flags shared by every command. They are the only options
// that live outside the database.
package root

import (
	"os"

	"github.com/spf13/pflag"
)

const (
	// DataDirEnv overrides the data directory when --data-dir is not given.
	DataDirEnv = "GOFI_DATA_DIR"
	// LogLevelEnv sets the log level when --log-level is not given.
	LogLevelEnv = "GOFI_LOG_LEVEL"
	// defaultLogLevel is the log level when neither the flag nor the variable is set.
	defaultLogLevel = "info"
)

// RootFlags contains the persistent flags of the root command.
type RootFlags struct {
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the lowest level written to the log file.
	LogLevel string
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

	logLevel := os.Getenv(LogLevelEnv)
	if logLevel == "" {
		logLevel = defaultLogLevel
	}

	// --log-level: Lowest level written to the log file
	flags.StringVar(
		&rf.LogLevel,
		"log-level",
		logLevel,
		"Log level: debug, info, warn or error (env "+LogLevelEnv+")",
	)
}

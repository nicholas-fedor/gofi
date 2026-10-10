// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package root

import (
	"os"

	"github.com/spf13/pflag"
)

// Flags contains the persistent flags of the root command.
type Flags struct {
	// logLevelFlag is the bound --log-level flag, which tells whether the command line gave it.
	logLevelFlag *pflag.Flag
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the --log-level value, or the GOFI_LOG_LEVEL default. [Flags.Level] resolves
	// it with --debug.
	LogLevel string
	// Debug asks for the debug log level, as --log-level debug does.
	Debug bool
}

const (
	// DataDirEnv overrides the data directory when --data-dir is not given.
	DataDirEnv = "GOFI_DATA_DIR"
	// LogLevelEnv sets the log level when --log-level is not given.
	LogLevelEnv = "GOFI_LOG_LEVEL"
	// defaultLogLevel is the log level when neither the flag nor the variable is set.
	defaultLogLevel = "info"
	// debugLogLevel is the log level --debug stands for.
	debugLogLevel = "debug"
	// logLevelName is the name of the --log-level flag.
	logLevelName = "log-level"
)

// Bind attaches the root flags to the provided persistent flag set.
//
// Parameters:
//   - flags: the root command's persistent flags.
func (rf *Flags) Bind(flags *pflag.FlagSet) {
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
		logLevelName,
		logLevel,
		"Log level: debug, info, warn or error (env "+LogLevelEnv+")",
	)

	// --debug: Shorthand for --log-level debug
	flags.BoolVar(
		&rf.Debug,
		debugLogLevel,
		false,
		"Log at the debug level, as --log-level debug does (--log-level wins when both are given)",
	)

	rf.logLevelFlag = flags.Lookup(logLevelName)
}

// Level returns the lowest level written to the log file. A --log-level on the command line
// wins. Otherwise --debug asks for the debug level, ahead of GOFI_LOG_LEVEL, as a flag comes
// before the environment. Without either flag, it is GOFI_LOG_LEVEL, or info.
//
// Returns:
//   - string: the log level, such as debug or info.
func (rf *Flags) Level() string {
	given := rf.logLevelFlag != nil && rf.logLevelFlag.Changed
	if rf.Debug && !given {
		return debugLogLevel
	}

	return rf.LogLevel
}

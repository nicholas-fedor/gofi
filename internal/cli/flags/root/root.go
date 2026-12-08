// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package root

import (
	"github.com/spf13/pflag"
)

// Flags contains the persistent flags of the root command.
type Flags struct {
	// dataDirFlag is the bound --data-dir flag, which tells whether the command line gave it.
	dataDirFlag *pflag.Flag
	// logLevelFlag is the bound --log-level flag, which tells whether the command line gave it.
	logLevelFlag *pflag.Flag
	// DataDir is the --data-dir value, or GOFI_DATA_DIR once [Flags.FromEnv] takes it. It
	// replaces the data directory when not empty.
	DataDir string
	// LogLevel is the --log-level value, or GOFI_LOG_LEVEL once [Flags.FromEnv] takes it, or info.
	// [Flags.Level] resolves it with --debug.
	LogLevel string
	// Debug asks for the debug log level, as --log-level debug does.
	Debug bool
}

const (
	// dataDirEnv overrides the data directory when --data-dir is not given.
	dataDirEnv = "GOFI_DATA_DIR"
	// logLevelEnv sets the log level when --log-level is not given.
	logLevelEnv = "GOFI_LOG_LEVEL"
	// defaultLogLevel is the log level when both the flag and the variable are unset.
	defaultLogLevel = "info"
	// debugLogLevel is the log level --debug stands for.
	debugLogLevel = "debug"
	// dataDirName is the name of the --data-dir flag.
	dataDirName = "data-dir"
	// logLevelName is the name of the --log-level flag.
	logLevelName = "log-level"
)

// Bind attaches the root flags to the provided persistent flag set, with their built-in
// defaults, which the help and the reference show. [Flags.FromEnv] takes the environment once
// the command line is parsed.
//
// Parameters:
//   - flags: the root command's persistent flags.
func (rf *Flags) Bind(flags *pflag.FlagSet) {
	// --data-dir: Directory for the database and other data
	flags.StringVar(
		&rf.DataDir,
		dataDirName,
		"",
		"Directory for the database and other data (env "+dataDirEnv+")",
	)

	// --log-level: Lowest level written to the log file
	flags.StringVar(
		&rf.LogLevel,
		logLevelName,
		defaultLogLevel,
		"Log level: debug, info, warn or error (env "+logLevelEnv+")",
	)

	// --debug: Shorthand for --log-level debug
	flags.BoolVar(
		&rf.Debug,
		debugLogLevel,
		false,
		"Log at the debug level, as --log-level debug does (--log-level wins when both are given)",
	)

	rf.dataDirFlag, rf.logLevelFlag = flags.Lookup(dataDirName), flags.Lookup(logLevelName)
}

// FromEnv takes GOFI_DATA_DIR and GOFI_LOG_LEVEL for the flags the command line did not give. A
// flag comes before the environment, and the environment before the built-in default. A variable
// that is empty changes nothing. It runs once the command line is parsed and before the command
// reads the flags.
//
// Parameters:
//   - getenv: reads an environment variable, such as [os.Getenv].
func (rf *Flags) FromEnv(getenv func(key string) string) {
	if dir := getenv(dataDirEnv); dir != "" && !fromCommandLine(rf.dataDirFlag) {
		rf.DataDir = dir
	}

	if level := getenv(logLevelEnv); level != "" && !fromCommandLine(rf.logLevelFlag) {
		rf.LogLevel = level
	}
}

// Level returns the lowest level written to the log file. A --log-level on the command line
// comes first. Otherwise --debug asks for the debug level, ahead of GOFI_LOG_LEVEL, as a flag
// comes before the environment. Without either flag, it is GOFI_LOG_LEVEL, or info.
//
// Returns:
//   - string: the log level, such as debug or info.
func (rf *Flags) Level() string {
	if rf.Debug && !fromCommandLine(rf.logLevelFlag) {
		return debugLogLevel
	}

	return rf.LogLevel
}

// fromCommandLine reports whether the command line gave a bound flag.
//
// Parameters:
//   - flag: the flag, or nil for flags built without [Flags.Bind].
//
// Returns:
//   - bool: whether the command line set it.
func fromCommandLine(flag *pflag.Flag) bool {
	return flag != nil && flag.Changed
}

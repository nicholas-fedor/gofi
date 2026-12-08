// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package root

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers:
//   - the built-in defaults the help shows.
//   - the environment FromEnv takes for a flag the command line did not give.
//   - parsing explicit flags.
//   - the log level --debug resolves to beside --log-level and GOFI_LOG_LEVEL.
func TestBind(t *testing.T) {
	t.Parallel()

	// tests lists the values of the environment and the arguments, with the data directory, the
	// --log-level value and the resolved log level they give.
	tests := []struct {
		// env holds the environment variables FromEnv reads.
		env map[string]string
		// name names the case.
		name string
		// args are the command line arguments.
		args []string
		// wantDataDir is the data directory.
		wantDataDir string
		// wantLogLevel is the --log-level value.
		wantLogLevel string
		// wantLevel is the resolved log level.
		wantLevel string
		// wantDebug is the --debug value.
		wantDebug bool
	}{
		{
			name:         "defaults",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: ""},
			wantLogLevel: "info",
			wantLevel:    "info",
		},
		{
			name:         "environment",
			env:          map[string]string{dataDirEnv: "/env/data", logLevelEnv: "debug"},
			wantDataDir:  "/env/data",
			wantLogLevel: "debug",
			wantLevel:    "debug",
		},
		{
			name:         "flags win",
			env:          map[string]string{dataDirEnv: "/env/data", logLevelEnv: "debug"},
			args:         []string{"--data-dir", "/flag/data", "--log-level", "warn"},
			wantDataDir:  "/flag/data",
			wantLogLevel: "warn",
			wantLevel:    "warn",
		},
		{
			name:         "debug alone",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: ""},
			args:         []string{"--debug"},
			wantLogLevel: "info",
			wantLevel:    "debug",
			wantDebug:    true,
		},
		{
			name:         "log level wins over debug",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: ""},
			args:         []string{"--debug", "--log-level", "warn"},
			wantLogLevel: "warn",
			wantLevel:    "warn",
			wantDebug:    true,
		},
		{
			name:         "log level wins in either order",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: ""},
			args:         []string{"--log-level", "error", "--debug"},
			wantLogLevel: "error",
			wantLevel:    "error",
			wantDebug:    true,
		},
		{
			name:         "debug wins over the environment",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: "warn"},
			args:         []string{"--debug"},
			wantLogLevel: "warn",
			wantLevel:    "debug",
			wantDebug:    true,
		},
		{
			name:         "debug turned off",
			env:          map[string]string{dataDirEnv: "", logLevelEnv: "warn"},
			args:         []string{"--debug=false"},
			wantLogLevel: "warn",
			wantLevel:    "warn",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)

			var rf Flags
			rf.Bind(flags)
			require.NoError(t, flags.Parse(tt.args))

			assert.Empty(t, flags.Lookup("data-dir").DefValue, "help shows the built-in default")
			assert.Equal(t, "info", flags.Lookup("log-level").DefValue, "help shows the built-in default")

			rf.FromEnv(func(key string) string { return tt.env[key] })

			assert.Equal(t, tt.wantDataDir, rf.DataDir)
			assert.Equal(t, tt.wantLogLevel, rf.LogLevel)
			assert.Equal(t, tt.wantDebug, rf.Debug)
			assert.Equal(t, tt.wantLevel, rf.Level())
		})
	}
}

// TestLevelUnbound covers the flags of a command built without Bind, as the tests of other
// commands build them. The log level they hold is the level, and Debug still asks for debug.
func TestLevelUnbound(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "warn", (&Flags{logLevelFlag: nil, DataDir: "", LogLevel: "warn", Debug: false}).Level())
	assert.Equal(t, "debug", (&Flags{logLevelFlag: nil, DataDir: "", LogLevel: "warn", Debug: true}).Level())
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package root

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBind covers the defaults taken from the environment and parsing explicit flags. It sets
// environment variables, so it does not run in parallel.
func TestBind(t *testing.T) {
	// tests lists environment values and arguments with the data directory and log level
	// they resolve to.
	tests := []struct {
		env          map[string]string
		name         string
		args         []string
		wantDataDir  string
		wantLogLevel string
	}{
		{
			name:         "defaults",
			env:          map[string]string{DataDirEnv: "", LogLevelEnv: ""},
			wantLogLevel: "info",
		},
		{
			name:         "environment",
			env:          map[string]string{DataDirEnv: "/env/data", LogLevelEnv: "debug"},
			wantDataDir:  "/env/data",
			wantLogLevel: "debug",
		},
		{
			name:         "flags win",
			env:          map[string]string{DataDirEnv: "/env/data", LogLevelEnv: "debug"},
			args:         []string{"--data-dir", "/flag/data", "--log-level", "warn"},
			wantDataDir:  "/flag/data",
			wantLogLevel: "warn",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			flags := pflag.NewFlagSet("test", pflag.ContinueOnError)

			var rf Flags
			rf.Bind(flags)
			require.NoError(t, flags.Parse(tt.args))

			assert.Equal(t, tt.wantDataDir, rf.DataDir)
			assert.Equal(t, tt.wantLogLevel, rf.LogLevel)
		})
	}
}

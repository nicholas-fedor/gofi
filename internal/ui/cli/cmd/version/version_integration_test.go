// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/version"
)

// TestVersionCommand covers the default, verbose and JSON outputs and rejecting arguments.
func TestVersionCommand(t *testing.T) {
	t.Parallel()

	var verbose bytes.Buffer
	require.NoError(t, metadata.PrintVerbose(&verbose))

	// tests lists version arguments with a check of the output, or whether the command fails.
	tests := []struct {
		check   func(t *testing.T, out string)
		name    string
		args    []string
		wantErr bool
	}{
		{
			name: "default",
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.Equal(t, metadata.Name+" "+metadata.String()+"\n", out)
			},
		},
		{
			name: "verbose",
			args: []string{"--verbose"},
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.Equal(t, verbose.String(), out)
			},
		},
		{
			name: "json",
			args: []string{"--json"},
			check: func(t *testing.T, out string) {
				t.Helper()

				var info metadata.VersionInfo
				require.NoError(t, json.Unmarshal([]byte(out), &info))
				assert.Equal(t, metadata.GetInfo(), info)
			},
		},
		{name: "extra argument", args: []string{"extra"}, wantErr: true},
		{name: "unknown flag", args: []string{"--nope"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out, errOut bytes.Buffer

			cmd := version.NewCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)

			err := cmd.ExecuteContext(t.Context())
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			tt.check(t, out.String())
		})
	}
}

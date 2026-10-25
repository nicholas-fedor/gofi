// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/version"
)

// TestVersionCommand covers the default, verbose and JSON outputs and rejecting arguments.
func TestVersionCommand(t *testing.T) {
	t.Parallel()

	info := build.Read()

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
				assert.Equal(t, info.String()+"\n", out)
			},
		},
		{
			name: "verbose",
			args: []string{"--verbose"},
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.True(t, strings.HasPrefix(out, "name:      gofi\nversion:   "+info.Version+"\n"), out)
				assert.Contains(t, out, "goVersion: "+info.GoVersion+"\n")
			},
		},
		{
			name: "json",
			args: []string{"--json"},
			check: func(t *testing.T, out string) {
				t.Helper()

				var got build.Info
				require.NoError(t, json.Unmarshal([]byte(out), &got))
				assert.Equal(t, info, got)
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

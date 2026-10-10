// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestRun covers the exit codes of a run: success, a generation failure and bad flags.
func TestRun(t *testing.T) {
	t.Parallel()

	// tests lists arguments, built from a fresh directory, with the exit code and a fragment of
	// what the run reports.
	tests := []struct {
		args       func(dir string) []string
		name       string
		wantStderr string
		want       int
	}{
		{
			name:       "writes the pages",
			args:       func(dir string) []string { return []string{"-out", filepath.Join(dir, "cli")} },
			want:       0,
			wantStderr: "",
		},
		{
			name:       "output under a file",
			args:       func(dir string) []string { return []string{"-out", filepath.Join(dir, "go.mod", "cli")} },
			want:       exitFailure,
			wantStderr: "docgen:",
		},
		{
			name:       "unknown flag",
			args:       func(string) []string { return []string{"-no-such-flag"} },
			want:       exitUsage,
			wantStderr: "flag provided but not defined",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), pageMode))

			var stderr bytes.Buffer

			assert.Equal(t, tt.want, run(tt.args(dir), &stderr))
			assert.Contains(t, stderr.String(), tt.wantStderr)
		})
	}
}

// TestDocument covers the pages of gofi's real command tree, so a change to the shipped commands
// shows up here. The bootstrap flags' environment variables are set to prove the pages show the
// built-in defaults instead, so the test does not run in parallel.
func TestDocument(t *testing.T) {
	t.Setenv(root.DataDirEnv, "/elsewhere/data")
	t.Setenv(root.LogLevelEnv, "debug")

	out := t.TempDir()
	require.NoError(t, document(out))

	for _, name := range []string{
		indexFile,
		"gofi_auth_init.md",
		"gofi_completion_bash.md",
		"gofi_config_set.md",
		"gofi_queue_add.md",
		"gofi_scrobble_lastfm_login.md",
		"gofi_source_add_jellyfin.md",
		"gofi_theme_import.md",
		"gofi_version.md",
	} {
		assert.FileExists(t, filepath.Join(out, name))
	}

	for _, name := range []string{"gofi_debug.md", "gofi_debug_play.md", "gofi_help.md"} {
		assert.NoFileExists(t, filepath.Join(out, name), "hidden and help commands get no page")
	}

	index, err := os.ReadFile(filepath.Join(out, indexFile))
	require.NoError(t, err)
	assert.Contains(t, string(index), "| `--log-level` | string | `info` |")
	assert.NotContains(t, string(index), "/elsewhere/data")
}

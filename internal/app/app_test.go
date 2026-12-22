// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// captureFile returns a temporary file to use in place of a standard stream.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - *os.File: the file, open for writing.
func captureFile(t *testing.T, name string) *os.File {
	t.Helper()

	file, err := os.Create(filepath.Join(t.TempDir(), name))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, file.Close()) })

	return file
}

// readFile returns what was written to file.
//
// Parameters:
//   - t: the test.
//   - file: the file.
//
// Returns:
//   - string: its contents.
func readFile(t *testing.T, file *os.File) string {
	t.Helper()

	data, err := os.ReadFile(file.Name())
	require.NoError(t, err)

	return string(data)
}

// TestRun covers the exit codes for a command that succeeds and one that fails, and the error
// line on standard error. Every case runs a subcommand or fails before the root command would
// start the TUI. It replaces os.Args, os.Stdout, and os.Stderr, so it does not run in parallel.
func TestRun(t *testing.T) {
	// tests lists each command line with its exit code, a fragment of standard output, and
	// the exact standard error.
	tests := []struct {
		name     string
		wantOut  string
		wantErr  string
		args     []string
		wantCode int
	}{
		{name: "success", args: []string{"version"}, wantCode: 0, wantOut: "gofi "},
		{
			name:     "failure",
			args:     []string{"--no-such-flag"},
			wantCode: 1,
			wantErr:  "gofi: unknown flag: --no-such-flag\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			savedArgs, savedOut, savedErr := os.Args, os.Stdout, os.Stderr

			t.Cleanup(func() { os.Args, os.Stdout, os.Stderr = savedArgs, savedOut, savedErr })

			stdout, stderr := captureFile(t, "stdout"), captureFile(t, "stderr")
			os.Args = append([]string{"gofi"}, tt.args...)
			os.Stdout, os.Stderr = stdout, stderr

			assert.Equal(t, tt.wantCode, Run())

			if tt.wantOut != "" {
				assert.Contains(t, readFile(t, stdout), tt.wantOut)
			}

			assert.Equal(t, tt.wantErr, readFile(t, stderr))
		})
	}
}

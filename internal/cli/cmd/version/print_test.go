// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
)

// described returns a description with a fixed toolchain and platform.
//
// Parameters:
//   - commitSHA: the commit.
//   - buildTime: the build time.
//
// Returns:
//   - build.Info: the description.
func described(commitSHA, buildTime string) build.Info {
	return build.Info{
		Name: build.Name, Version: "v1.2.3", CommitSHA: commitSHA, BuildTime: buildTime,
		GoVersion: "go1.99.0", OS: "linux", Arch: "amd64",
	}
}

// TestPrintDefault writes the name, the version, and the commit on one line.
func TestPrintDefault(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	require.NoError(t, printDefault(&out, described("abc123", "")))
	assert.Equal(t, "gofi v1.2.3 (abc123)\n", out.String())
}

// TestPrintVerbose writes one aligned line per known field.
func TestPrintVerbose(t *testing.T) {
	t.Parallel()

	const tail = "goVersion: go1.99.0\nos:        linux\narch:      amd64\n"

	// tests lists descriptions with the exact verbose text written for each.
	tests := []struct {
		name string
		info build.Info
		want string
	}{
		{
			name: "bare",
			info: described("", ""),
			want: "name:      gofi\nversion:   v1.2.3\n" + tail,
		},
		{
			name: "full",
			info: described("abc123", "bad time"),
			want: "name:      gofi\nversion:   v1.2.3\ncommitSha: abc123\nbuildTime: bad time\n" + tail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			require.NoError(t, printVerbose(&out, tt.info))
			assert.Equal(t, tt.want, out.String())
		})
	}
}

// TestPrintJSON writes the description as indented JSON with the documented field names.
func TestPrintJSON(t *testing.T) {
	t.Parallel()

	info := described("abc123", "2025-01-15 12:00:00 UTC")

	var out bytes.Buffer
	require.NoError(t, printJSON(&out, info))

	var got build.Info
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, info, got)
	assert.JSONEq(t, `{
  "name": "gofi",
  "version": "v1.2.3",
  "commitSha": "abc123",
  "buildTime": "2025-01-15 12:00:00 UTC",
  "goVersion": "go1.99.0",
  "os": "linux",
  "arch": "amd64"
}
`, out.String())
}

// TestPrintWriteErrors wraps a failed write with what was being written.
func TestPrintWriteErrors(t *testing.T) {
	t.Parallel()

	// tests lists each printer with the context its error names.
	tests := []struct {
		write printer
		name  string
		want  string
	}{
		{name: "default", write: printDefault, want: "write default output"},
		{name: "verbose", write: printVerbose, want: "write verbose output"},
		{name: "json", write: printJSON, want: "encode json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.write(failWriter{}, described("", ""))
			require.ErrorIs(t, err, errWrite)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

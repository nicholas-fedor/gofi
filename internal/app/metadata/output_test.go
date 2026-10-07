// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// TestPrintDefault covers the single-line output. It changes package globals, so it does not
// run in parallel.
func TestPrintDefault(t *testing.T) {
	setBuild(t, "v1.2.3", "abc123", "")

	var out bytes.Buffer
	require.NoError(t, PrintDefault(&out))
	assert.Equal(t, "gofi v1.2.3 (abc123)\n", out.String())
}

// TestPrintVerbose covers the multi-line output with and without the optional lines. It
// changes package globals, so it does not run in parallel.
func TestPrintVerbose(t *testing.T) {
	tail := "goVersion: " + GetGoVersion() + "\n" +
		"os:        " + runtime.GOOS + "\n" +
		"arch:      " + runtime.GOARCH + "\n"

	// tests lists the optional build fields for each case and the full verbose output.
	tests := []struct {
		name      string
		commitSHA string
		buildTime string
		want      string
	}{
		{
			name: "bare",
			want: "name:      gofi\nversion:   v1.2.3\n" + tail,
		},
		{
			name:      "full",
			commitSHA: "abc123",
			buildTime: "bad time",
			want: "name:      gofi\nversion:   v1.2.3\ncommitSha: abc123\n" +
				"buildTime: bad time\n" + tail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBuild(t, "v1.2.3", tt.commitSHA, tt.buildTime)

			var out bytes.Buffer
			require.NoError(t, PrintVerbose(&out))
			assert.Equal(t, tt.want, out.String())
		})
	}
}

// TestPrintJSON covers the JSON output decoding back to the same info. It changes package
// globals, so it does not run in parallel.
func TestPrintJSON(t *testing.T) {
	setBuild(t, "v1.2.3", "abc123", "")

	var out bytes.Buffer
	require.NoError(t, PrintJSON(&out))

	var got VersionInfo
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, GetInfo(), got)
	assert.Contains(t, out.String(), "\n  \"version\": \"v1.2.3\"", "the output is indented")
}

// TestPrintWriteErrors covers every printer wrapping a failed write.
func TestPrintWriteErrors(t *testing.T) {
	t.Parallel()

	// tests lists each printer and the context its write error is wrapped with.
	tests := []struct {
		printer func(io.Writer) error
		name    string
		want    string
	}{
		{name: "default", printer: PrintDefault, want: "write default output"},
		{name: "verbose", printer: PrintVerbose, want: "write verbose output"},
		{name: "json", printer: PrintJSON, want: "encode json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.printer(failWriter{})
			require.ErrorIs(t, err, errWrite)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

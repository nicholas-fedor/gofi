// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/version"
)

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// render returns what printer writes.
func render(t *testing.T, printer func(io.Writer) error) string {
	t.Helper()

	var out bytes.Buffer
	require.NoError(t, printer(&out))

	return out.String()
}

// TestSelectPrinter covers each flag combination, with JSON taking precedence over verbose.
func TestSelectPrinter(t *testing.T) {
	t.Parallel()

	// tests lists flag combinations and the printer selectPrinter must choose for each.
	tests := []struct {
		want  func(io.Writer) error
		name  string
		flags version.Flags
	}{
		{name: "default", flags: version.Flags{JSON: false, Verbose: false}, want: metadata.PrintDefault},
		{name: "verbose", flags: version.Flags{JSON: false, Verbose: true}, want: metadata.PrintVerbose},
		{name: "json", flags: version.Flags{JSON: true, Verbose: false}, want: metadata.PrintJSON},
		{name: "json wins", flags: version.Flags{JSON: true, Verbose: true}, want: metadata.PrintJSON},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, render(t, tt.want), render(t, selectPrinter(&tt.flags)))
		})
	}
}

// TestHandleVersionOutputWriteError covers a failed write being wrapped.
func TestHandleVersionOutputWriteError(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{}
	cmd.SetOut(failWriter{})

	err := handleVersionOutput(cmd, &version.Flags{})
	require.ErrorIs(t, err, errWrite)
	assert.Contains(t, err.Error(), "print version")
}

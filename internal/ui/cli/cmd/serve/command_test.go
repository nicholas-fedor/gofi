// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package serve

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// errRun is the failure the service in TestNewCommandFails returns.
var errRun = errors.New("audio device busy")

// serveCmd returns the serve command under a root command with the root flags bound, as gofi
// registers it.
//
// Parameters:
//   - t: the test.
//   - run: the service the command runs.
//
// Returns:
//   - *cobra.Command: the root command.
func serveCmd(t *testing.T, run Service) *cobra.Command {
	t.Helper()

	flags := &root.Flags{}
	rootCmd := &cobra.Command{Use: "gofi", SilenceUsage: true, SilenceErrors: true}
	flags.Bind(rootCmd.PersistentFlags())
	rootCmd.AddCommand(NewCommand(flags, run))
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)

	return rootCmd
}

// TestNewCommand covers serve starting the service with the data directory and the log level
// the root flags give.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	var dataDir, logLevel string

	rootCmd := serveCmd(t, func(_ context.Context, dir, level string) error {
		dataDir, logLevel = dir, level

		return nil
	})
	rootCmd.SetArgs([]string{"serve", "--data-dir", "/srv/gofi", "--debug"})

	require.NoError(t, rootCmd.ExecuteContext(t.Context()))
	assert.Equal(t, "/srv/gofi", dataDir)
	assert.Equal(t, "debug", logLevel)
}

// TestNewCommandFails covers the service's failure, which serve returns as is, and an argument,
// which serve refuses before starting anything.
func TestNewCommandFails(t *testing.T) {
	t.Parallel()

	rootCmd := serveCmd(t, func(context.Context, string, string) error { return errRun })
	rootCmd.SetArgs([]string{"serve"})
	require.ErrorIs(t, rootCmd.ExecuteContext(t.Context()), errRun)

	rootCmd = serveCmd(t, func(context.Context, string, string) error {
		assert.Fail(t, "the service started")

		return nil
	})
	rootCmd.SetArgs([]string{"serve", "extra"})
	require.Error(t, rootCmd.ExecuteContext(t.Context()))
}

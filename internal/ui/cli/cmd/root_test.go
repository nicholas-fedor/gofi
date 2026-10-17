// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNewRootCmd covers the persistent flags and their defaults. Every case in it stops before
// the root command runs, because running it starts the TUI.
func TestNewRootCmd(t *testing.T) {
	t.Parallel()

	root := NewRootCmd(accounts.Connector{})

	assert.Equal(t, "gofi", root.Use)
	assert.True(t, root.SilenceUsage)
	assert.True(t, root.SilenceErrors)
	require.NotNil(t, root.RunE)

	for _, name := range []string{"data-dir", "log-level", "debug"} {
		assert.NotNil(t, root.PersistentFlags().Lookup(name), name)
	}
}

// TestRootRejects covers arguments and flags the root command refuses before it would start
// the TUI.
func TestRootRejects(t *testing.T) {
	t.Parallel()

	// tests lists root arguments that fail and a fragment of each error.
	tests := []struct {
		name string
		want string
		args []string
	}{
		{name: "unknown flag", args: []string{"--no-such-flag"}, want: "unknown flag"},
		{name: "unknown command", args: []string{"no-such-command"}, want: "unknown command"},
		{name: "flag without value", args: []string{"--data-dir"}, want: "needs an argument"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := NewRootCmd(accounts.Connector{})
			root.SetArgs(tt.args)
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)

			err := root.ExecuteContext(t.Context())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// TestRootHelp covers printing help, which returns without starting the TUI.
func TestRootHelp(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	root := NewRootCmd(accounts.Connector{})
	root.SetArgs([]string{"--help"})
	root.SetOut(&out)
	root.SetErr(io.Discard)

	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Contains(t, out.String(), "gofi is a terminal music player")
	assert.Contains(t, out.String(), "library")
	assert.NotContains(t, out.String(), "\n  debug ", "the debug command is hidden")
}

// TestRootRunsSubcommand covers dispatching to a subcommand through the root command.
func TestRootRunsSubcommand(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	root := NewRootCmd(accounts.Connector{})
	root.SetArgs([]string{"version"})
	root.SetOut(&out)

	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Regexp(t, `^gofi \S+`, out.String())
}

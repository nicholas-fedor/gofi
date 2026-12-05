// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// refusePlayer returns a player that fails the test when the root command starts it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Player: the player.
func refusePlayer(t *testing.T) Player {
	t.Helper()

	return func(context.Context, string, string) error {
		assert.Fail(t, "the player started")

		return nil
	}
}

// TestNewRootCmd covers the persistent flags and their defaults. Every case in it stops before
// the root command runs, because running it starts the player.
func TestNewRootCmd(t *testing.T) {
	t.Parallel()

	root := NewRootCmd(source.Deps{}, nil, refusePlayer(t), refusePlayer(t))

	assert.Equal(t, "gofi", root.Use)
	assert.True(t, root.SilenceUsage)
	assert.True(t, root.SilenceErrors)
	require.NotNil(t, root.RunE)

	for _, name := range []string{"data-dir", "log-level", "debug"} {
		assert.NotNil(t, root.PersistentFlags().Lookup(name), name)
	}
}

// TestRootRejects covers arguments and flags the root command refuses before it would start
// the player.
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

			root := NewRootCmd(source.Deps{}, nil, refusePlayer(t), refusePlayer(t))
			root.SetArgs(tt.args)
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)

			err := root.ExecuteContext(t.Context())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// TestRootHelp covers printing help, which returns without starting the player.
func TestRootHelp(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	root := NewRootCmd(source.Deps{}, nil, refusePlayer(t), refusePlayer(t))
	root.SetArgs([]string{"--help"})
	root.SetOut(&out)
	root.SetErr(io.Discard)

	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Contains(t, out.String(), "gofi is a terminal music player")
	assert.Contains(t, out.String(), "local")
	assert.NotContains(t, out.String(), "\n  debug ", "the debug command is hidden")
}

// TestRootRunsSubcommand covers dispatching to a subcommand through the root command.
func TestRootRunsSubcommand(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	root := NewRootCmd(source.Deps{}, nil, refusePlayer(t), refusePlayer(t))
	root.SetArgs([]string{"version"})
	root.SetOut(&out)

	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Regexp(t, `^gofi \S+`, out.String())
}

// TestRootStartsPlayer covers the root command without a subcommand, which starts the player with
// the data directory and the log level its flags give.
func TestRootStartsPlayer(t *testing.T) {
	t.Parallel()

	var dataDir, logLevel string

	root := NewRootCmd(source.Deps{}, nil, func(_ context.Context, dir, level string) error {
		dataDir, logLevel = dir, level

		return nil
	}, refusePlayer(t))
	root.SetArgs([]string{"--data-dir", "/srv/gofi", "--debug"})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	require.NoError(t, root.ExecuteContext(t.Context()))
	assert.Equal(t, "/srv/gofi", dataDir)
	assert.Equal(t, "debug", logLevel)
}

// TestRegisterCmds covers registering every subcommand on the root command.
func TestRegisterCmds(t *testing.T) {
	t.Parallel()

	rootCmd := &cobra.Command{Use: "gofi"}
	registerCmds(rootCmd, &root.Flags{}, source.Deps{}, nil, nil)

	names := make([]string, 0, len(rootCmd.Commands()))
	for _, sub := range rootCmd.Commands() {
		names = append(names, sub.Name())
	}

	assert.ElementsMatch(t, []string{
		"auth", "config", "debug", "doctor", "favorite", "history", "local", "playlist", "podcast", "radio",
		"scrobble", "serve", "source", "theme", "version",
		"play", "pause", "resume", "toggle", "stop", "next", "prev", "seek", "volume", "repeat",
		"shuffle", "sleep", "status", "queue", "quit",
	}, names)
}

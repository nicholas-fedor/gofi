// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// TestWithPlayer covers a command failing with ipc.ErrNotRunning while no gofi runs on the data
// directory and then reaching a gofi that serves on its socket.
func TestWithPlayer(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	next := &cobra.Command{
		Use: "next",
		RunE: withPlayer(&root.Flags{DataDir: data}, func(cmd *cobra.Command, _ []string, player Player) error {
			return player.Next(cmd.Context())
		}),
	}
	next.SetArgs([]string{})
	next.SetOut(io.Discard)
	next.SetErr(io.Discard)

	require.ErrorIs(t, next.ExecuteContext(t.Context()), ipc.ErrNotRunning)

	startInstance(t, data)
	require.NoError(t, next.ExecuteContext(t.Context()))
}

// TestWrap covers these cases:
//   - server errors passing through as they are.
//   - other failures getting the action that failed.
//   - success returning nil.
func TestWrap(t *testing.T) {
	t.Parallel()

	server := &ipc.Error{Message: "remove from queue: queue entry not found", Code: ipc.CodeInvalidParams}

	assert.Equal(t, server, wrap("remove from queue", server), "a server error is not wrapped again")
	require.EqualError(t, wrap("resume", errWrite), "resume: write refused")
	require.NoError(t, wrap("resume", nil))
}

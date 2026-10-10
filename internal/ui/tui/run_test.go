// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestUnreachable covers every account staying listed, in order and without a server, with
// the reason no server could be built, so the TUI still shows each one with its error.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	all := []accounts.Account{{ID: 3, Name: "attic", Kind: "subsonic"}, {ID: 4, Name: "plex", Kind: "plex"}}

	conns := unreachable(all, secrets.ErrNotFound)
	require.Len(t, conns, 2)

	for i, conn := range conns {
		assert.Equal(t, all[i], conn.Acct)
		assert.Nil(t, conn.Server)
		require.ErrorIs(t, conn.Err, secrets.ErrNotFound)
	}

	assert.Empty(t, unreachable(nil, secrets.ErrNotFound))
}

// TestRunError covers the program's exit error: a clean quit and a kill are no failure, while a
// recovered panic, which bubbletea reports as a kill, and any other error fail the run.
func TestRunError(t *testing.T) {
	t.Parallel()

	// tests lists each exit error and whether the run fails.
	tests := []struct {
		// err is the error the program returned.
		err error
		// name names the case.
		name string
		// fails reports whether the run fails.
		fails bool
	}{
		{name: "clean quit", err: nil, fails: false},
		{name: "killed", err: tea.ErrProgramKilled, fails: false},
		{name: "panic", err: fmt.Errorf("%w: %w", tea.ErrProgramKilled, tea.ErrProgramPanic), fails: true},
		{name: "other", err: errors.New("terminal gone"), fails: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := runError(tt.err)
			if !tt.fails {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.err)
		})
	}
}

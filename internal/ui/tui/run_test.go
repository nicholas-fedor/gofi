// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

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

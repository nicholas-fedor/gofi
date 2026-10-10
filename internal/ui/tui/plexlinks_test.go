// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// TestAccountAdminPlex covers linking a Plex server through the fake plex.tv, named Plex and
// registered with its tokens kept, then linking it again, which keeps its ID, and a link to an
// account its server is no longer on.
func TestAccountAdminPlex(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	creds, ctx := secretstest.NewMemory(), t.Context()
	admin, sources := linkAdmin(t, creds, fake.URL())

	link, err := admin.StartPlex(ctx)
	require.NoError(t, err)

	choices, err := admin.WaitPlex(ctx, link)
	require.NoError(t, err)
	require.Len(t, choices, 1)

	added, err := admin.AddPlex(ctx, link, &choices[0])
	require.NoError(t, err)
	assert.Equal(t, plexSourceName, added.Acct.Name)
	assert.Contains(t, sources, remote.Key(&added.Acct))
	assert.Len(t, creds.Items(), 2)

	again, err := admin.StartPlex(ctx)
	require.NoError(t, err)

	_, err = admin.WaitPlex(ctx, again)
	require.NoError(t, err)

	relinked, err := admin.RelinkPlex(ctx, remote.Key(&added.Acct), again)
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, relinked.Acct.ID)

	moved := added.Acct
	moved.Extra = map[string]string{remote.ExtraPlexMachine: "elsewhere", remote.ExtraPlexClient: "c"}
	_, err = accounts.Relink(ctx, admin.db, creds, &moved, map[string]secrets.Secret{"token": secrets.New("t")})
	require.NoError(t, err)

	gone, err := admin.StartPlex(ctx)
	require.NoError(t, err)

	_, err = admin.WaitPlex(ctx, gone)
	require.NoError(t, err)

	_, err = admin.RelinkPlex(ctx, remote.Key(&added.Acct), gone)
	require.ErrorIs(t, err, errPlexServerGone)

	_, err = admin.RelinkPlex(ctx, remote.Key(&added.Acct), link)
	require.ErrorIs(t, err, remote.ErrNotLinked, "a link whose server was added holds no token")
}

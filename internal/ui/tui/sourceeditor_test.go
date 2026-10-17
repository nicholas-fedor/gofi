// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestAccountAdminEditSubsonic covers editing a Subsonic server: a test with the stored
// credentials and with a new password, a rename that keeps its key and registers it again, a
// name another source has, which changes nothing, and a refused password.
func TestAccountAdminEditSubsonic(t *testing.T) {
	t.Parallel()

	server, creds, ctx := navidromeFake(t), secretstest.NewMemory(), t.Context()
	admin, sources := linkAdmin(t, creds, "")

	first, _, err := admin.AddSubsonic(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)

	second, _, err := admin.AddSubsonic(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)

	key := first.Acct.Key()
	kept := subsonic.Edit{Password: secrets.Secret{}, URL: server.URL, User: "nick"}

	login, err := admin.TestSubsonicEdit(ctx, key, &kept)
	require.NoError(t, err)
	assert.Equal(t, menuServerCount, login.Albums, "the stored token logs in")

	fresh := subsonic.Edit{Password: boardSecret(), URL: server.URL, User: "nick"}
	_, err = admin.TestSubsonicEdit(ctx, key, &fresh)
	require.NoError(t, err)

	delete(sources, key)

	edited, err := admin.EditSubsonic(ctx, key, "Home", &kept)
	require.NoError(t, err)
	assert.Equal(t, "Home", edited.Acct.Name)
	assert.Equal(t, key, edited.Acct.Key(), "the key stays")
	assert.Contains(t, sources, key, "the server is registered again")

	_, err = admin.EditSubsonic(ctx, key, second.Acct.Name, &kept)
	require.ErrorIs(t, err, accounts.ErrExists)

	wrong := subsonic.Edit{Password: secrets.New("wrong"), URL: server.URL, User: "nick"}
	_, err = admin.EditSubsonic(ctx, key, "Other", &wrong)
	require.Error(t, err)

	all, err := accounts.List(ctx, admin.db)
	require.NoError(t, err)
	assert.Equal(t, []string{"Home", second.Acct.Name}, []string{all[0].Name, all[1].Name}, "a failed edit renames nothing")

	_, err = admin.TestSubsonicEdit(ctx, "navidrome:99", &kept)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAccountAdminEditJellyfin covers editing a Jellyfin server: a rename that keeps its token,
// a new sign-in with a password and with Quick Connect, each keeping its key, and a name gofi
// keeps for its own sources, which is refused before anything changes.
func TestAccountAdminEditJellyfin(t *testing.T) {
	t.Parallel()

	server, creds, ctx := jellyfinFake(t), secretstest.NewMemory(), t.Context()
	admin, _ := linkAdmin(t, creds, "")

	added, err := admin.AddJellyfinPassword(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)

	key := added.Acct.Key()

	renamed, err := admin.EditJellyfin(ctx, key, "Den", server.URL)
	require.NoError(t, err)
	assert.Equal(t, "Den", renamed.Acct.Name)

	signed, err := admin.EditJellyfinPassword(ctx, key, "Den", server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, signed.Acct.ID)

	qc, err := admin.StartJellyfinEdit(ctx, key, server.URL)
	require.NoError(t, err)
	assert.Equal(t, designtest.BoardQuickCode, qc.Code())

	quick, err := admin.EditJellyfinQuick(ctx, key, "Attic", qc)
	require.NoError(t, err)
	assert.Equal(t, "Attic", quick.Acct.Name)
	assert.Equal(t, key, quick.Acct.Key())

	_, err = admin.EditJellyfin(ctx, key, "local", server.URL)
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = admin.EditJellyfinPassword(ctx, key, "Attic", server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	_, err = admin.StartJellyfinEdit(ctx, "jellyfin:99", server.URL)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAccountAdminRenameSource covers renaming a server, which keeps its key and is refused for
// a name outside the allowed form, and an edit with no secrets store, which fails closed.
func TestAccountAdminRenameSource(t *testing.T) {
	t.Parallel()

	server, creds, ctx := navidromeFake(t), secretstest.NewMemory(), t.Context()
	admin, _ := linkAdmin(t, creds, "")

	added, _, err := admin.AddSubsonic(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)

	key := added.Acct.Key()

	renamed, err := admin.RenameSource(ctx, key, "Upstairs")
	require.NoError(t, err)
	assert.Equal(t, "Upstairs", renamed.Acct.Name)
	assert.Equal(t, key, renamed.Acct.Key())

	_, err = admin.RenameSource(ctx, key, "no spaces")
	require.ErrorIs(t, err, accounts.ErrBadName)

	closed, _, _ := serverAdmin(t, nil)
	_, err = closed.RenameSource(ctx, key, "Upstairs")
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	_, err = closed.StartJellyfinEdit(ctx, key, server.URL)
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	_, err = closed.TestSubsonicEdit(ctx, key, &subsonic.Edit{Password: secrets.Secret{}, URL: server.URL})
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

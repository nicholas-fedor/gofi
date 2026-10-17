// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestServerLink covers a sign-in with the short code: the code and how long it stays valid, no
// server before approval, a wait that checks until the user approves it, the account's server
// added with both tokens kept in the secrets store and the address of the fake plex.tv, and the
// account token dropped after.
func TestServerLink(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 2, [2]int{1, 0})
	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()

	link, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	assert.Equal(t, plextest.LinkCode, link.Code())
	assert.Equal(t, plextest.LinkExpiresIn*time.Second, link.ExpiresIn())

	_, err = link.Servers(ctx)
	require.ErrorIs(t, err, ErrNotLinked)

	require.NoError(t, link.Wait(ctx, time.Millisecond))

	servers, err := link.Servers(ctx)
	require.NoError(t, err)
	require.Len(t, Choices(servers), 1)

	added, err := link.Add(ctx, db, creds, "Plex", &servers[0])
	require.NoError(t, err)
	assert.Equal(t, fake.URL(), added.URL)
	assert.Equal(t, fake.URL(), added.Extra[ExtraTV], "a plex.tv other than the real one is kept")
	assert.Equal(t, plextest.Machine, added.Extra[ExtraMachine])

	token, err := creds.Get(ctx, secrets.Item(added.ID, FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal())

	_, err = link.Servers(ctx)
	require.ErrorIs(t, err, ErrNotLinked, "the account token is dropped after the add")

	_, err = link.Add(ctx, db, creds, "Again", &servers[0])
	require.ErrorIs(t, err, ErrNotLinked)
}

// TestServerRelink covers signing in to a Plex source again, which keeps its ID and name and
// stores the new tokens.
func TestServerRelink(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()

	first, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	require.NoError(t, first.Wait(ctx, time.Millisecond))

	servers, err := first.Servers(ctx)
	require.NoError(t, err)

	added, err := first.Add(ctx, db, creds, "Plex", &servers[0])
	require.NoError(t, err)

	fake.Expire()

	again, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	require.NoError(t, again.Wait(ctx, time.Millisecond))

	servers, err = again.Servers(ctx)
	require.NoError(t, err)

	relinked, err := again.Relink(ctx, db, creds, &added, &servers[0])
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, "Plex", relinked.Name)

	token, err := creds.Get(ctx, secrets.Item(added.ID, FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the server's new token is kept")

	_, err = again.Relink(ctx, db, creds, &added, &servers[0])
	require.ErrorIs(t, err, ErrNotLinked)
}

// TestServerAuth covers a sign-in with the long code, which the link to approve carries, and
// which says nothing of how long it stays valid.
func TestServerAuth(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})

	link, err := StartAuth(t.Context(), httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)
	assert.Contains(t, link.AuthURL(), "code=abcdefgh")
	assert.Zero(t, link.ExpiresIn())

	_, err = StartAuth(t.Context(), httpx.NewClient(), "::", "client-1")
	require.Error(t, err)

	_, err = StartLink(t.Context(), httpx.NewClient(), "::", "client-1")
	require.Error(t, err)
}

// TestServerLinkWaitEnds covers a wait nobody approves: one whose context ends, and one whose code
// expires, which says so.
func TestServerLinkWaitEnds(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 1000, [2]int{1, 0})
	ctx := t.Context()

	link, err := StartLink(ctx, httpx.NewClient(), fake.URL(), "client-1")
	require.NoError(t, err)

	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()

	err = link.Wait(short, time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ErrLinkExpired)

	link.expires = time.Now().Add(20 * time.Millisecond)

	require.ErrorIs(t, link.Wait(ctx, time.Millisecond), ErrLinkExpired)
}

// TestServerChoices covers offering the servers the account owns, and every server when it owns
// none.
func TestServerChoices(t *testing.T) {
	t.Parallel()

	shared := Resource{Name: "Friend", Owned: false}
	own := Resource{Name: "Den", Owned: true}

	assert.Equal(t, []Resource{own}, Choices([]Resource{shared, own}))
	assert.Equal(t, []Resource{shared}, Choices([]Resource{shared}))
	assert.Empty(t, Choices(nil))
}

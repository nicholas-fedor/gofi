// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// TestLinkAdd covers adding the approved account: the client ID, the client secret and the
// refresh token reach the secrets store, one item each, and nothing else does; the account
// records the username, the redirect address and soundcloud.com; and the source it connects to
// plays from the stored sign-in.
func TestLinkAdd(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds := openDB(t), secretstest.NewMemory()
	link := startLink(t, fake)

	require.NoError(t, link.Paste(t.Context(), browse(t, fake, link)))

	added, err := link.Add(t.Context(), db, creds, "SoundCloud")
	require.NoError(t, err)
	assert.Equal(t, accounts.KindSoundCloud, added.Kind)
	assert.Equal(t, "nick", added.User)
	assert.Equal(t, Home, added.URL)
	assert.Equal(t, link.Redirect(), added.Extra[ExtraRedirect])
	assert.ElementsMatch(t, []string{FieldClientID, FieldClientSecret, FieldRefreshToken}, added.Fields)
	assert.Len(t, creds.Items(), 3)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &added))

	_, err = link.Add(t.Context(), db, creds, "Other")
	require.ErrorIs(t, err, ErrNotApproved, "the link forgets the refresh token once stored")

	src, err := Connect(t.Context(), creds, &added, fake.Client(), "")
	require.NoError(t, err)

	summary, err := src.Summary(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Summary{User: "nick", Playlists: 5}, summary)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &added), "the rotated token is stored")
}

// TestLinkRelink covers signing in again: a new sign-in started with the app the account keeps
// listens where the account's redirect address says, and its approval replaces the refresh token,
// keeping the account's ID.
func TestLinkRelink(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	db, creds := openDB(t), secretstest.NewMemory()
	first := startLink(t, fake)

	require.NoError(t, first.Paste(t.Context(), browse(t, fake, first)))

	added, err := first.Add(t.Context(), db, creds, "SoundCloud")
	require.NoError(t, err)
	require.NoError(t, first.Close())

	again, err := StartAgain(t.Context(), fake.Client(), "", creds, &added)
	require.NoError(t, err)

	t.Cleanup(func() { _ = again.Close() })

	assert.Equal(t, added.Extra[ExtraRedirect], again.Redirect())
	require.NoError(t, again.Paste(t.Context(), browse(t, fake, again)))

	relinked, err := again.Relink(t.Context(), db, creds, &added)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, fake.Refresh(), storedRefreshOf(t, creds, &relinked))

	_, err = StartAgain(t.Context(), fake.Client(), "", secretstest.NewMemory(), &added)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

// storedRefreshOf returns the refresh token the store keeps for an account.
func storedRefreshOf(t *testing.T, creds secrets.Store, acct *accounts.Account) string {
	t.Helper()

	value, err := creds.Get(t.Context(), secrets.Item(acct.ID, FieldRefreshToken))
	require.NoError(t, err)

	return value.Reveal()
}

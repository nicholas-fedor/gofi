// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
)

// TestForgetGoogle covers forgetting a source's Google account: it needs the secrets store to
// delete the client and the refresh token, then records the cookies it is given with no channel
// and no credentials, keeping the source's ID and key, so its queued and playlist entries stay
// its own. A forgotten Google account cannot turn on again without a sign-in, and forgetting a
// source that keeps nothing never opens the store.
func TestForgetGoogle(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()
	key := f.add(t, MethodCookies, cookieInputs("firefox", "")).Key

	signInAgain(t, f, key, clientInputs())

	acct, err := f.manager.ByKey(ctx, key)
	require.NoError(t, err)
	assert.True(t, KeepsGoogle(&acct))

	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	_, err = ForgetGoogle(ctx, f.db, nil, &acct, firefox)
	require.ErrorIs(t, err, secrets.ErrUnavailable, "the Google secrets cannot be left behind")

	back, err := ForgetGoogle(ctx, f.db, f.creds, &acct, firefox)
	require.NoError(t, err)
	assert.Empty(t, back.User, "the channel goes with the Google account")
	assert.Empty(t, back.Fields)
	assert.False(t, KeepsGoogle(&back))
	assert.Empty(t, f.creds.Items(), "the client and the refresh token are deleted")
	assertLogin(t, &back, "cookies from Firefox")

	_, err = Kind{}.Revise(&back, cookieInputs("firefox", ""))
	require.NoError(t, err)

	on := cookieInputs("firefox", "")
	on.Text[FieldGoogle] = GoogleOn

	_, err = Kind{}.Revise(&back, on)
	require.ErrorIs(t, err, ErrGoogleLink, "a forgotten Google account signs in again")

	none, err := ForgetGoogle(ctx, f.db, nil, &back, nil)
	require.NoError(t, err, "forgetting with nothing kept never opens the store")
	assert.Empty(t, none.Extra)

	found, err := f.manager.ByKey(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, acct.ID, found.ID)
	assert.Empty(t, found.Extra)
	assert.Empty(t, found.User)

	gone := found
	gone.ID += 100

	_, err = ForgetGoogle(ctx, f.db, nil, &gone, nil)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// assertLogin checks how an account reads back.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//   - summary: its sign-in's summary.
func assertLogin(t *testing.T, acct *accounts.Account, summary string) {
	t.Helper()

	login, err := LoginOf(acct)
	require.NoError(t, err)
	assert.Equal(t, summary, login.Summary())
}

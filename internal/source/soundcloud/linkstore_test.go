// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// storedRefreshOf returns the refresh token the store keeps for an account.
func storedRefreshOf(t *testing.T, creds secrets.Store, acct *accounts.Account) string {
	t.Helper()

	value, err := creds.Get(t.Context(), secrets.Item(acct.ID, signin.FieldRefreshToken))
	require.NoError(t, err)

	return value.Reveal()
}

// TestStartAgain covers a new sign-in with the app an account keeps, which listens where the
// account's redirect address says, and an account whose app the store does not hold.
func TestStartAgain(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()
	acct.Extra[soundcloudkind.ExtraRedirect] = "http://127.0.0.1:0/callback"

	link, err := StartAgain(t.Context(), fake.Client(), "", signedIn(t, fake), &acct)
	require.NoError(t, err)

	t.Cleanup(func() { _ = link.Close() })

	require.NoError(t, link.Listening())

	_, err = StartAgain(t.Context(), fake.Client(), "", secretstest.NewMemory(), &acct)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

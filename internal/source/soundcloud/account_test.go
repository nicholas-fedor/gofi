// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// TestConnect covers building the source from the stored sign-in, which sends nothing until its
// first call. It covers a store that is missing a credential, which signing in again fixes. It
// also covers no store at all.
func TestConnect(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	acct := testAccount()

	src, err := Connect(t.Context(), signedIn(t, fake), &acct, fake.Client(), "")
	require.NoError(t, err)
	assert.Equal(t, "soundcloud:7", src.key)
	assert.Empty(t, fake.Calls())
	assert.Zero(t, fake.Refreshes())

	_, err = Connect(t.Context(), secretstest.NewMemory(), &acct, fake.Client(), "")
	require.ErrorIs(t, err, source.ErrSignIn)
	require.ErrorIs(t, err, secrets.ErrNotFound)

	_, err = Connect(t.Context(), nil, &acct, fake.Client(), "")
	require.ErrorIs(t, err, secrets.ErrUnavailable)
}

// TestRedirectOf covers the redirect address an account signed in with, and the default for an
// account that records none.
func TestRedirectOf(t *testing.T) {
	t.Parallel()

	acct := testAccount()
	acct.Extra[soundcloudkind.ExtraRedirect] = "http://127.0.0.1:9000/callback"
	assert.Equal(t, "http://127.0.0.1:9000/callback", redirectOf(&acct))

	acct.Extra = nil
	assert.Equal(t, soundcloudkind.RedirectURI, redirectOf(&acct))
	assert.Equal(t, "http://127.0.0.1:8765/callback", soundcloudkind.RedirectURI)
}

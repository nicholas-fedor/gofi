// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// fakeHTTP returns an HTTP client for tests that send nothing.
func fakeHTTP() *http.Client {
	return &http.Client{}
}

// TestSummary covers the card's summary of the username and the playlists the Playlists view
// lists, Likes and Reposts among them. It also covers a store that could not keep a renewed
// refresh token. The summary reports it while the account works on.
func TestSummary(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	src, creds := connected(t, fake)

	described, err := src.Describe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "nick, 5 playlists", described)

	creds.SetDown(true)
	fake.DropAccess()

	_, err = src.Summary(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SoundCloud: keep the renewed sign-in")

	_, err = src.Describe(t.Context())
	require.Error(t, err)

	creds.SetDown(false)

	summary, err := src.Summary(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 5, summary.Playlists)

	assert.Equal(t, "nick, 1 playlist", Summary{User: "nick", Playlists: 1}.String())
}

// TestNotes covers the notes starting over once they hold as many refs as they keep.
func TestNotes(t *testing.T) {
	t.Parallel()

	kept := newNotes()
	for i := range maxNotes {
		kept.byRef[string(rune(i))] = note{}
	}

	kept.keep("soundcloud:tracks:1", note{artwork: "a"})

	found, ok := kept.get("soundcloud:tracks:1")
	assert.True(t, ok)
	assert.Equal(t, "a", found.artwork)
	assert.Len(t, kept.byRef, 1)
}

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
	acct.Extra[extraRedirect] = "http://127.0.0.1:9000/callback"
	assert.Equal(t, "http://127.0.0.1:9000/callback", redirectOf(&acct))

	acct.Extra = nil
	assert.Equal(t, auth.RedirectURI, redirectOf(&acct))
	assert.Equal(t, "http://127.0.0.1:8765/callback", auth.RedirectURI)
}

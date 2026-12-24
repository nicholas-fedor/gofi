// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/catalog"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestSourceAdmin covers the fake answering as the Sources board's details read and recording
// each change of search and removal. It also covers the fake failing as it is told to.
func TestSourceAdmin(t *testing.T) {
	t.Parallel()

	admin := BoardSourceAdmin()

	listed, err := admin.Accounts(t.Context())
	require.NoError(t, err)

	keys := make([]string, 0, len(listed))
	for i := range listed {
		keys = append(keys, listed[i].Key())
	}

	assert.Equal(t, []string{JellyfinKey, designtest.ServerKey, PlexKey}, keys)

	backend, err := admin.Backend(t.Context())
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend)

	folders, err := admin.Folders(t.Context())
	require.NoError(t, err)
	assert.Len(t, folders, 2)

	require.NoError(t, admin.SetInSearch(t.Context(), PlexKey, true))
	require.NoError(t, admin.Remove(t.Context(), PlexKey))
	assert.Equal(t, []string{PlexKey + "=true"}, admin.Searched)
	assert.Equal(t, []string{PlexKey}, admin.Removed)

	admin.SearchErr, admin.RemoveErr = errTest, errTest
	require.ErrorIs(t, admin.SetInSearch(t.Context(), PlexKey, false), errTest)
	require.ErrorIs(t, admin.Remove(t.Context(), PlexKey), errTest)
}

// TestSourceAccounts covers the YouTube and SoundCloud accounts of the card boards. It checks their
// keys, the YouTube account's sign-in with and without the Google account, and the Google account's
// client and token it keeps or not.
func TestSourceAccounts(t *testing.T) {
	t.Parallel()

	google := YouTubeGoogleAccount()
	assert.Equal(t, YouTubeKey, google.Key())
	assert.True(t, youtubelogin.KeepsGoogle(&google))

	login, err := youtubelogin.Of(&google)
	require.NoError(t, err)
	assert.True(t, login.Google)
	assert.Equal(t, "nick", login.Channel)
	require.NotNil(t, login.Cookies)
	assert.Equal(t, "brave", login.Cookies.Browser)

	off := YouTubeGoogleOffAccount()
	assert.True(t, youtubelogin.KeepsGoogle(&off))

	cookies := YouTubeCookiesAccount()
	assert.False(t, youtubelogin.KeepsGoogle(&cookies))

	login, err = youtubelogin.Of(&cookies)
	require.NoError(t, err)
	assert.False(t, login.Google)

	sc := SoundCloudAccount()
	assert.Equal(t, SoundCloudKey, sc.Key())
	assert.Equal(t, "https://soundcloud.com", sc.URL)
}

// TestTestedServers covers the fake servers counting their tests and summaries, and answering as
// they are told to.
func TestTestedServers(t *testing.T) {
	t.Parallel()

	server := &TestedServer{Err: errTest, Tests: 0}

	tested, err := server.Test(t.Context())
	require.ErrorIs(t, err, errTest)
	assert.Zero(t, tested)
	assert.Equal(t, 1, server.Tests)

	found, err := server.Search(t.Context(), "anything", catalog.KindAll, 1)
	require.NoError(t, err)
	assert.Empty(t, found.Albums)

	read := source.Tested{Limits: nil, User: "nick", Playlists: 6, Counted: true}
	account := &SummarizingServer{
		Err: nil, Tests: 0, Account: read, Summaries: 0,
	}

	summary, err := account.Test(t.Context())
	require.NoError(t, err)
	assert.Equal(t, read, summary)
	assert.Equal(t, 1, account.Summaries)
}

// TestSecretsKeeper covers the store failing each check and each keep with its error, and counting
// them apart.
func TestSecretsKeeper(t *testing.T) {
	t.Parallel()

	keeper := &SecretsKeeper{Err: secrets.ErrUnavailable}

	require.ErrorIs(t, keeper.CheckSecrets(t.Context()), secrets.ErrUnavailable)
	require.ErrorIs(t, keeper.CheckSecrets(t.Context()), secrets.ErrUnavailable)
	require.ErrorIs(t, keeper.KeepSecretsFile(t.Context(), nil), secrets.ErrUnavailable)

	checks, keeps := keeper.Calls()
	assert.Equal(t, 2, checks)
	assert.Equal(t, 1, keeps)

	assert.NoError(t, (&SecretsKeeper{}).CheckSecrets(t.Context()), "a store with no error opens")
}

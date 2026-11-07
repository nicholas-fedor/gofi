// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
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

// TestSourceAccounts covers the YouTube and SoundCloud accounts of the card boards: their keys,
// the YouTube account's sign-in with and without the Google account, and the Google account's
// client and token it keeps or not.
func TestSourceAccounts(t *testing.T) {
	t.Parallel()

	google := YouTubeGoogleAccount()
	assert.Equal(t, YouTubeKey, google.Key())
	assert.True(t, youtubekind.KeepsGoogle(&google))

	login, err := youtubekind.LoginOf(&google)
	require.NoError(t, err)
	assert.True(t, login.Google)
	assert.Equal(t, "nick", login.Channel)
	require.NotNil(t, login.Cookies)
	assert.Equal(t, "brave", login.Cookies.Browser)

	off := YouTubeGoogleOffAccount()
	assert.True(t, youtubekind.KeepsGoogle(&off))

	cookies := YouTubeCookiesAccount()
	assert.False(t, youtubekind.KeepsGoogle(&cookies))

	login, err = youtubekind.LoginOf(&cookies)
	require.NoError(t, err)
	assert.False(t, login.Google)

	sc := SoundCloudAccount()
	assert.Equal(t, SoundCloudKey, sc.Key())
	assert.Equal(t, soundcloudkind.Home, sc.URL)
}

// TestTestedServers covers the fake servers counting their tests and summaries and answering as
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

	read := source.Tested{User: "nick", Playlists: 6, Counted: true}
	account := &SummarizingServer{
		Err: nil, Tests: 0, Account: read, Summaries: 0,
	}

	summary, err := account.Test(t.Context())
	require.NoError(t, err)
	assert.Equal(t, read, summary)
	assert.Equal(t, 1, account.Summaries)
}

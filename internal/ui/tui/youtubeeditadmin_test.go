// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// loginOfSource reads how a source the admin built reaches the account.
//
// Parameters:
//   - t: the test.
//   - src: the source.
//
// Returns:
//   - string: the sign-in, as its summary names it.
func loginOfSource(t *testing.T, src *Source) string {
	t.Helper()

	yt, ok := src.Searcher.(*youtube.Source)
	require.True(t, ok)

	login := yt.Login()

	return login.Summary()
}

// TestAccountAdminEditYouTube covers editing a YouTube source in place: a source with no account
// renamed and switched to Brave's cookies, keeping its key and registering again, then to a
// Google account alone, which signs in through the device flow, then renamed while it keeps the
// Google account, given Zen's cookies beside it, and back to no account, which keeps its
// credentials, unused. A source that keeps no Google sign-in cannot turn one on.
func TestAccountAdminEditYouTube(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()

	added, err := f.admin.AddYouTube(ctx)
	require.NoError(t, err)

	cookies := youtube.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Google: false}

	edited, err := f.admin.EditYouTube(ctx, added.Key, "Tubes", cookies)
	require.NoError(t, err)
	assert.Equal(t, added.Key, edited.Key)
	assert.Equal(t, "Tubes", edited.Name)
	assert.Equal(t, "cookies from Brave", loginOfSource(t, &edited))
	assert.True(t, holds(t, f.registry, edited.Key))

	_, err = f.admin.EditYouTube(ctx, added.Key, "Tubes", youtube.Login{Google: true})
	require.ErrorIs(t, err, youtube.ErrGoogleLink)

	link, err := f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	google, err := f.admin.EditYouTubeGoogle(ctx, added.Key, "Mine", link, nil)
	require.NoError(t, err)
	assert.Equal(t, "Mine", google.Name)
	assert.Equal(t, "Google account · nick", loginOfSource(t, &google))
	assert.Len(t, f.creds.Items(), 3)

	renamed, err := f.admin.EditYouTube(ctx, added.Key, "Ours", youtube.Login{Google: true})
	require.NoError(t, err)
	assert.Equal(t, "Ours", renamed.Name)
	assert.Equal(t, "Google account · nick", loginOfSource(t, &renamed), "the Google account stays")

	zen := youtube.Login{Cookies: &browsers.Cookies{Browser: "zen", Profile: ""}, Google: true}

	beside, err := f.admin.EditYouTube(ctx, added.Key, "Ours", zen)
	require.NoError(t, err)
	assert.Equal(t, "cookies from Zen · Google account · nick", loginOfSource(t, &beside))
	assert.Len(t, f.creds.Items(), 3, "keeping the Google account keeps its credentials")

	none, err := f.admin.EditYouTube(ctx, added.Key, "Ours", youtube.Login{})
	require.NoError(t, err)
	assert.Equal(t, "no account", loginOfSource(t, &none))
	assert.Len(t, f.creds.Items(), 3, "no account keeps the Google sign-in, unused")

	_, err = f.admin.EditYouTube(ctx, "youtube:99", "Ours", cookies)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAccountAdminEditYouTubeBoth covers a source with browser cookies and a Google account: a
// sign-in from its card adds the Google account beside the cookies, and the Edit dialog keeps
// both when it saves unchanged and when it signs in to Google again with the cookies checked,
// and keeps the cookies alone once the Google account is unchecked, which keeps its credentials
// in the secrets store, so checking it again uses them with no new sign-in, and its client ID
// reads back for the dialog. Removing the source deletes them, as the account lists them still.
func TestAccountAdminEditYouTubeBoth(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()
	both := "cookies from Brave · Google account · nick"

	added, err := f.admin.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "brave", Profile: ""})
	require.NoError(t, err)

	link, err := f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	signed, err := f.admin.RelinkYouTube(ctx, added.Key, link)
	require.NoError(t, err)
	assert.Equal(t, both, loginOfSource(t, &signed))

	brave := &browsers.Cookies{Browser: "brave", Profile: ""}

	saved, err := f.admin.EditYouTube(ctx, added.Key, "Both", youtube.Login{Cookies: brave, Google: true})
	require.NoError(t, err)
	assert.Equal(t, "Both", saved.Name)
	assert.Equal(t, both, loginOfSource(t, &saved))

	link, err = f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	again, err := f.admin.EditYouTubeGoogle(ctx, added.Key, "Both", link, brave)
	require.NoError(t, err)
	assert.Equal(t, both, loginOfSource(t, &again))
	assert.Len(t, f.creds.Items(), 3)

	left, err := f.admin.EditYouTube(ctx, added.Key, "Both", youtube.Login{Cookies: brave, Google: false})
	require.NoError(t, err)
	assert.Equal(t, "cookies from Brave", loginOfSource(t, &left))
	assert.Len(t, f.creds.Items(), 3, "unchecking the Google account keeps its credentials")

	id, err := f.admin.YouTubeClient(ctx, added.Key)
	require.NoError(t, err)
	assert.Equal(t, googletest.ClientID, id.Reveal())

	back, err := f.admin.EditYouTube(ctx, added.Key, "Both", youtube.Login{Cookies: brave, Google: true})
	require.NoError(t, err, "checking it again needs no sign-in")
	assert.Equal(t, both, loginOfSource(t, &back))
	assert.Len(t, f.creds.Items(), 3)

	acct, err := f.admin.find(ctx, added.Key)
	require.NoError(t, err)
	require.NoError(t, accounts.Remove(ctx, f.admin.db, f.creds, &acct))
	assert.Empty(t, f.creds.Items(), "removing the source deletes everything")
}

// TestAccountAdminFoundBrowsers covers the browsers the admin finds on a computer with none
// installed, as the tests' empty home folder is: every browser, none found.
func TestAccountAdminFoundBrowsers(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{})

	found, err := f.admin.FoundBrowsers(t.Context())
	require.NoError(t, err)
	assert.Len(t, found, len(browsers.Names())+len(browsers.Forks()))

	for _, each := range found {
		assert.False(t, each.Found, each.Browser)
	}
}

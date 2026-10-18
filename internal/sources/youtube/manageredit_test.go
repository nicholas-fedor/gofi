// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestManagerEditYouTube covers editing a source with no account: to a browser's cookies and a
// new name, to a Google account it keeps no sign-in for, which fails, to a Google sign-in, then
// renaming it, adding cookies beside the Google account, and back to no account, which keeps the
// Google sign-in unused. A key no source has fails.
func TestManagerEditYouTube(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()

	added, err := f.manager.AddYouTube(ctx)
	require.NoError(t, err)

	key := added.Acct.Key()
	cookies := Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Google: false}

	edited, err := f.manager.EditYouTube(ctx, key, "Tubes", cookies)
	require.NoError(t, err)
	assert.Equal(t, key, edited.Acct.Key())
	assert.Equal(t, "Tubes", edited.Acct.Name)
	assert.Equal(t, "cookies from Brave", summaryOf(t, &edited))
	assert.True(t, holds(t, f.registry, key))

	_, err = f.manager.EditYouTube(ctx, key, "Tubes", Login{Google: true})
	require.ErrorIs(t, err, ErrGoogleLink)

	link, err := f.manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	google, err := f.manager.EditYouTubeGoogle(ctx, key, "Mine", link, nil)
	require.NoError(t, err)
	assert.Equal(t, "Mine", google.Acct.Name)
	assert.Equal(t, "Google account · nick", summaryOf(t, &google))
	assert.Len(t, f.creds.Items(), 3)

	renamed, err := f.manager.EditYouTube(ctx, key, "Ours", Login{Google: true})
	require.NoError(t, err)
	assert.Equal(t, "Ours", renamed.Acct.Name)
	assert.Equal(t, "Google account · nick", summaryOf(t, &renamed), "the Google account stays")

	zen := Login{Cookies: &browsers.Cookies{Browser: "zen", Profile: ""}, Google: true}

	beside, err := f.manager.EditYouTube(ctx, key, "Ours", zen)
	require.NoError(t, err)
	assert.Equal(t, "cookies from Zen · Google account · nick", summaryOf(t, &beside))
	assert.Len(t, f.creds.Items(), 3, "keeping the Google account keeps its credentials")

	none, err := f.manager.EditYouTube(ctx, key, "Ours", Login{})
	require.NoError(t, err)
	assert.Equal(t, "no account", summaryOf(t, &none))
	assert.Len(t, f.creds.Items(), 3, "no account keeps the Google sign-in, unused")

	_, err = f.manager.EditYouTube(ctx, "youtube:99", "Ours", cookies)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestManagerEditYouTubeBoth covers a source with cookies and a Google account beside them: signed
// in, saved with both, signed in again with both, the Google account unchecked, which keeps its
// credentials, its client ID read for the Edit dialog, and checked again, which needs no
// sign-in. Removing the source deletes every credential.
func TestManagerEditYouTubeBoth(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()
	both := "cookies from Brave · Google account · nick"

	added, err := f.manager.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "brave", Profile: ""})
	require.NoError(t, err)

	key := added.Acct.Key()

	link, err := f.manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	signed, err := f.manager.RelinkYouTube(ctx, key, link)
	require.NoError(t, err)
	assert.Equal(t, both, summaryOf(t, &signed))

	brave := &browsers.Cookies{Browser: "brave", Profile: ""}

	saved, err := f.manager.EditYouTube(ctx, key, "Both", Login{Cookies: brave, Google: true})
	require.NoError(t, err)
	assert.Equal(t, "Both", saved.Acct.Name)
	assert.Equal(t, both, summaryOf(t, &saved))

	link, err = f.manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	again, err := f.manager.EditYouTubeGoogle(ctx, key, "Both", link, brave)
	require.NoError(t, err)
	assert.Equal(t, both, summaryOf(t, &again))
	assert.Len(t, f.creds.Items(), 3)

	left, err := f.manager.EditYouTube(ctx, key, "Both", Login{Cookies: brave, Google: false})
	require.NoError(t, err)
	assert.Equal(t, "cookies from Brave", summaryOf(t, &left))
	assert.Len(t, f.creds.Items(), 3, "unchecking the Google account keeps its credentials")

	id, err := f.manager.YouTubeClient(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, googletest.ClientID, id.Reveal())

	back, err := f.manager.EditYouTube(ctx, key, "Both", Login{Cookies: brave, Google: true})
	require.NoError(t, err, "checking it again needs no sign-in")
	assert.Equal(t, both, summaryOf(t, &back))
	assert.Len(t, f.creds.Items(), 3)

	acct := back.Acct
	require.NoError(t, accounts.Remove(ctx, f.db, f.creds, &acct))
	assert.Empty(t, f.creds.Items(), "removing the source deletes everything")

	_, err = f.manager.YouTubeClient(ctx, key)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

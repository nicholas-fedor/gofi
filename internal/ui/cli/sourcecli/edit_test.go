// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestEditRefusals covers the edits refused before anything is asked or opened: a source that
// does not exist, an edit that changes nothing, a name another source has, a flag of another
// kind, and a new Jellyfin user without a new sign-in.
func TestEditRefusals(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()
	unused := &Options{
		Secrets: func(context.Context) (secrets.Store, error) { return nil, errSecretsOpened },
		Ask:     answers(),
	}

	for _, acct := range []accounts.Account{
		{Kind: remote.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true},
		{Kind: remote.KindJellyfin, Name: "den", URL: "https://jf.example", User: "nick", InSearch: true},
		{Kind: remote.KindPlex, Name: "plex", URL: "https://plex.example", InSearch: true},
		{Kind: accounts.KindYouTube, Name: "yt", URL: youtube.Home, InSearch: true},
	} {
		_, err := accounts.Add(ctx, sess.Store, nil, &acct, nil)
		require.NoError(t, err)
	}

	for _, tc := range []struct {
		name   string
		source string
		edit   Edit
		want   error
	}{
		{name: "unknown", source: "nowhere", edit: Edit{Name: "x"}, want: accounts.ErrNoAccount},
		{name: "nothing", source: "home", edit: Edit{}, want: ErrNothingToEdit},
		{name: "same name", source: "home", edit: Edit{Name: "home"}, want: ErrNothingToEdit},
		{name: "name taken", source: "home", edit: Edit{Name: "DEN", Password: true}, want: accounts.ErrExists},
		{name: "reserved", source: "home", edit: Edit{Name: "local"}, want: accounts.ErrReservedName},
		{name: "quick connect for subsonic", source: "home", edit: Edit{QuickConnect: true}, want: ErrEditFlag},
		{name: "cookies for jellyfin", source: "den", edit: Edit{Cookies: "zen"}, want: ErrEditFlag},
		{name: "url for plex", source: "plex", edit: Edit{URL: "https://x.example"}, want: ErrEditFlag},
		{name: "password for youtube", source: "yt", edit: Edit{Password: true}, want: ErrEditFlag},
		{name: "new jellyfin user", source: "den", edit: Edit{User: "other"}, want: ErrNewUserSignsIn},
		{name: "two youtube modes", source: "yt", edit: Edit{Cookies: "zen", NoAccount: true}, want: ErrYouTubeEditModes},
		{name: "unknown browser", source: "yt", edit: Edit{Cookies: "netscape"}, want: youtube.ErrBadBrowser},
		{name: "fork path", source: "yt", edit: Edit{Cookies: "zen:/home/me/.zen/x"}, want: youtube.ErrForkProfilePath},
	} {
		var out bytes.Buffer

		err := EditSource(ctx, &out, sess, tc.source, &tc.edit, unused)
		require.ErrorIs(t, err, tc.want, tc.name)
		assert.Empty(t, out.String(), tc.name)
	}

	var out bytes.Buffer

	require.NoError(t, EditSource(ctx, &out, sess, "plex", &Edit{Name: "Living-Room"}, unused),
		"a rename opens no secrets store")
	assert.Equal(t, "Renamed plex to Living-Room.\n", out.String())
}

// TestEditYouTube covers switching a YouTube source through its modes: no account to cookies
// and a new browser, which never open the secrets store, then a Google account, signed in again
// with the client it keeps, and back to no account, which deletes the client and the refresh
// token. The source keeps its ID and key throughout.
func TestEditYouTube(t *testing.T) {
	t.Parallel()

	sess, store, _ := fixture(t)
	ctx := t.Context()
	unopened := youTubeOptions(t, answering(t, "2026.08.19", nil))

	var out bytes.Buffer

	require.NoError(t, AddYouTube(ctx, &out, sess, "", noAccount(), unopened))

	added, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)

	out.Reset()
	require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, &Edit{Cookies: "zen:Work"}, unopened))
	assert.Equal(t, "Updated YouTube (cookies from Zen (Work)).\n", out.String())

	out.Reset()
	require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, &Edit{Cookies: "Brave"}, unopened))
	assert.Equal(t, "Updated YouTube (cookies from Brave).\n", out.String())

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
	google := &Edit{Google: true, Poll: time.Millisecond}

	out.Reset()
	require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, google,
		googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)))
	assert.Contains(t, out.String(), "GQVQ-JKEC")
	assert.Contains(t, out.String(), "Updated YouTube (Google account · nick).\n")
	assertNoSecrets(t, out.String())
	assert.Len(t, store.Items(), 3)

	out.Reset()
	require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, google, googleOptions(t, fake, store)),
		"signing in again uses the client the account keeps, asking nothing")

	out.Reset()
	require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, &Edit{NoAccount: true},
		googleOptions(t, fake, store)))
	assert.Equal(t, "Updated YouTube (no account).\n", out.String())
	assert.Empty(t, store.Items(), "the client and the refresh token are deleted")

	found, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, remote.Key(&added), remote.Key(&found))
	assert.Empty(t, found.Fields)
}

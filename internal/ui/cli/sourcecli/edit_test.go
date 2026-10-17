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

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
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
		{Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true},
		{Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example", User: "nick", InSearch: true},
		{Kind: accounts.KindPlex, Name: "plex", URL: "https://plex.example", InSearch: true},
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
		{name: "cookies and no account", source: "yt", edit: Edit{Cookies: "zen", NoAccount: true}, want: ErrYouTubeEditModes},
		{name: "cookies on and off", source: "yt", edit: Edit{Cookies: "zen", NoCookies: true}, want: ErrYouTubeEditModes},
		{name: "google on and off", source: "yt", edit: Edit{Google: true, NoGoogle: true}, want: ErrYouTubeEditModes},
		{name: "no google and no account", source: "yt", edit: Edit{NoGoogle: true, NoAccount: true}, want: ErrYouTubeEditModes},
		{name: "google and forget it", source: "yt", edit: Edit{Google: true, ForgetGoogle: true}, want: ErrYouTubeEditModes},
		{name: "no cookies for jellyfin", source: "den", edit: Edit{NoCookies: true}, want: ErrEditFlag},
		{name: "unknown browser", source: "yt", edit: Edit{Cookies: "netscape"}, want: browsers.ErrUnknown},
		{name: "fork path", source: "yt", edit: Edit{Cookies: "zen:/home/me/.zen/x"}, want: browsers.ErrForkProfilePath},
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

// TestEditYouTube covers turning a YouTube source's ways on and off, each on its own: cookies
// and a new browser, which never open the secrets store, then a Google account beside them,
// signed in again with the client it keeps, cookies off and on again while the Google account
// stays, then the Google account off and no account, which keep its client and refresh token,
// and --google, which turns the kept sign-in on again with no device step, none of which opens
// the store, then --forget-google, alone and with no account, which deletes them, after which
// --google signs in again. The source keeps its ID and key throughout.
func TestEditYouTube(t *testing.T) {
	t.Parallel()

	sess, store, _ := fixture(t)
	ctx := t.Context()
	unopened := youTubeOptions(t, answering(t, "2026.08.19", nil))

	var out bytes.Buffer

	require.NoError(t, AddYouTube(ctx, &out, sess, "", noAccount(), unopened))

	added, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)

	edit := func(change *Edit, opts *Options, want string) {
		t.Helper()

		out.Reset()
		require.NoError(t, EditSource(ctx, &out, sess, YouTubeName, change, opts))
		assert.Contains(t, out.String(), "Updated YouTube ("+want+").\n")
		assertNoSecrets(t, out.String())
	}

	edit(&Edit{Cookies: "zen:Work"}, unopened, "cookies from Zen (Work)")
	edit(&Edit{Cookies: "Brave"}, unopened, "cookies from Brave")

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
	google := &Edit{Google: true, Poll: time.Millisecond}

	edit(google, googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret),
		"cookies from Brave · Google account · nick")
	assert.Contains(t, out.String(), "GQVQ-JKEC")
	assert.Len(t, store.Items(), 3)

	edit(google, googleOptions(t, fake, store), "cookies from Brave · Google account · nick")

	edit(&Edit{NoCookies: true}, unopened, "Google account · nick")
	edit(&Edit{Cookies: "zen"}, unopened, "cookies from Zen · Google account · nick")
	assert.Len(t, store.Items(), 3, "the Google account keeps its client and refresh token")

	edit(&Edit{NoGoogle: true}, unopened, "cookies from Zen")
	assert.Len(t, store.Items(), 3, "turning Google off keeps its client and refresh token")

	edit(google, unopened, "cookies from Zen · Google account · nick")
	assert.NotContains(t, out.String(), "GQVQ-JKEC", "the kept sign-in turns on again with no device step")

	edit(&Edit{NoAccount: true}, unopened, "no account")
	assert.Len(t, store.Items(), 3, "no account keeps the Google sign-in too")

	edit(google, unopened, "Google account · nick")
	edit(&Edit{ForgetGoogle: true}, googleOptions(t, fake, store), "no account")
	assert.Empty(t, store.Items(), "forgetting deletes the client and the refresh token")

	edit(google, googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret),
		"Google account · nick")
	assert.Contains(t, out.String(), "GQVQ-JKEC", "a forgotten Google account signs in again")

	edit(&Edit{NoAccount: true, ForgetGoogle: true}, googleOptions(t, fake, store), "no account")
	assert.Empty(t, store.Items(), "the client and the refresh token are deleted")

	found, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, added.Key(), found.Key())
	assert.Empty(t, found.Fields)
}

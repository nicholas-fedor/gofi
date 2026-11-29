// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// TestEditRefusals covers the edits refused before anything is asked or opened:
//   - a source that does not exist.
//   - an edit that changes nothing.
//   - a name another source has.
//   - a flag of another kind.
//   - a new Jellyfin user without a new sign-in.
func TestEditRefusals(t *testing.T) {
	t.Parallel()

	sess, _, _ := fixture(t)
	ctx := t.Context()
	unused := &options{
		Secrets: func(context.Context) (secrets.Store, error) { return nil, errSecretsOpened },
		Ask:     answers(),
		Kinds:   testKinds(),
	}

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true},
		{Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example", User: "nick", InSearch: true},
		{Kind: accounts.KindPlex, Name: "plex", URL: "https://plex.example", InSearch: true},
		{Kind: accounts.KindYouTube, Name: "yt", URL: links.Home, InSearch: true},
	} {
		accountstest.Add(t, sess.Store, nil, &acct, nil)
	}

	for _, tc := range []struct {
		name   string
		source string
		edit   edit
		want   error
	}{
		{name: "unknown", source: "nowhere", edit: edit{Name: "x"}, want: accounts.ErrNoAccount},
		{name: "nothing", source: "home", edit: edit{}, want: errNothingToEdit},
		{name: "same name", source: "home", edit: edit{Name: "home"}, want: errNothingToEdit},
		{name: "name taken", source: "home", edit: edit{Name: "DEN", Password: true}, want: accounts.ErrExists},
		{name: "reserved", source: "home", edit: edit{Name: "local"}, want: accounts.ErrReservedName},
		{name: "quick connect for subsonic", source: "home", edit: edit{QuickConnect: true}, want: errEditFlag},
		{name: "cookies for jellyfin", source: "den", edit: edit{Cookies: "zen"}, want: errEditFlag},
		{name: "url for plex", source: "plex", edit: edit{URL: "https://x.example"}, want: errEditFlag},
		{name: "password for youtube", source: "yt", edit: edit{Password: true}, want: errEditFlag},
		{name: "new jellyfin user", source: "den", edit: edit{User: "other"}, want: accounts.ErrNewUserSignsIn},
		{name: "cookies and no account", source: "yt", edit: edit{Cookies: "zen", NoAccount: true}, want: errYouTubeEditModes},
		{name: "cookies on and off", source: "yt", edit: edit{Cookies: "zen", NoCookies: true}, want: errYouTubeEditModes},
		{name: "google on and off", source: "yt", edit: edit{Google: true, NoGoogle: true}, want: errYouTubeEditModes},
		{name: "no google and no account", source: "yt", edit: edit{NoGoogle: true, NoAccount: true}, want: errYouTubeEditModes},
		{name: "google and forget it", source: "yt", edit: edit{Google: true, ForgetGoogle: true}, want: errYouTubeEditModes},
		{name: "no cookies for jellyfin", source: "den", edit: edit{NoCookies: true}, want: errEditFlag},
		{name: "unknown browser", source: "yt", edit: edit{Cookies: "netscape"}, want: browsers.ErrUnknown},
	} {
		var out bytes.Buffer

		err := editSource(ctx, &out, sess, tc.source, &tc.edit, unused)
		require.ErrorIs(t, err, tc.want, tc.name)
		assert.Empty(t, out.String(), tc.name)
	}

	var out bytes.Buffer

	err := editSource(ctx, &out, sess, "yt", &edit{Cookies: "zen:/home/me/.zen/x"}, unused)
	require.EqualError(t, err, "a Firefox fork's profile is a name its profiles.ini gives, not a path", "fork path")
	assert.Empty(t, out.String(), "fork path")

	require.NoError(t, editSource(ctx, &out, sess, "plex", &edit{Name: "Living-Room"}, unused),
		"a rename opens no secrets store")
	assert.Equal(t, "Renamed plex to Living-Room.\n", out.String())
}

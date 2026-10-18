// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// youtubeAdminFixture is an account admin that adds YouTube sources against the fake Google,
// with what it registers them in.
type youtubeAdminFixture struct {
	// admin is the admin.
	admin *accountAdmin
	// api is the fake Google.
	api *googletest.Fake
	// creds is the in-memory secrets store the admin keeps credentials in.
	creds *secretstest.Memory
	// registry receives the sources.
	registry *sources.Registry
	// paste takes the first source that plays links.
	paste *linkHolder
}

// newYouTubeAdmin returns an admin with an empty database, the in-memory secrets store, the fake
// Google and a yt-dlp that is found but never run.
//
// Parameters:
//   - t: the test.
//   - opts: how the fake Google answers.
//
// Returns:
//   - *youtubeAdminFixture: the fixture.
func newYouTubeAdmin(t *testing.T, opts *googletest.Options) *youtubeAdminFixture {
	t.Helper()

	db := youtubeDB(t)
	api := googletest.New(t, opts)
	creds := secretstest.NewMemory()
	registry := sources.NewRegistry()
	paste := newLinkHolder(nil)

	admin := newAccountAdmin(&adminDeps{
		creds: secrets.NewHolder(creds, nil, nil), registry: registry, connector: testConnector(), http: api.Client(), queue: nil, db: db,
		cfg: settings.New(db, settings.Builtin()), plexTV: "",
		videos: videoTools{find: anyYtdlp, probe: nil, paste: paste, poll: time.Millisecond},
	})

	return &youtubeAdminFixture{admin: admin, api: api, creds: creds, registry: registry, paste: paste}
}

// holds reports whether the registry holds a source under key.
//
// Parameters:
//   - t: the test.
//   - registry: the registry.
//   - key: the key.
//
// Returns:
//   - bool: whether a source is registered under key.
func holds(t *testing.T, registry *sources.Registry, key string) bool {
	t.Helper()

	_, err := registry.Open(t.Context(), &playback.Item{Source: key, Ref: ""})

	return !errors.Is(err, sources.ErrUnknownSource)
}

// TestAccountAdminAddYouTube covers adding a YouTube source with no account and with browser
// cookies: each is named YouTube, or with the next number when the name is taken in any case,
// registers, keeps nothing in the secrets store, and the first plays links.
func TestAccountAdminAddYouTube(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{})
	ctx := t.Context()

	_, err := accounts.Add(ctx, f.admin.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: youtube.Home, InSearch: true,
	}, nil)
	require.NoError(t, err)

	anon, err := f.admin.AddYouTube(ctx)
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", anon.Name, "youtube is taken in another case")
	assert.True(t, holds(t, f.registry, anon.Key))
	assert.Same(t, anon.Searcher, f.paste.current())

	cookies, err := f.admin.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: "work"})
	require.NoError(t, err)
	assert.Equal(t, "YouTube-3", cookies.Name)
	assert.True(t, holds(t, f.registry, cookies.Key))
	assert.Same(t, anon.Searcher, f.paste.current(), "the first source added keeps the links")

	yt, ok := cookies.Searcher.(*youtube.Source)
	require.True(t, ok)

	login := yt.Login()
	assert.Equal(t, "cookies from Firefox (work)", login.Summary())
	assert.Empty(t, f.creds.Items(), "neither keeps credentials")
}

// TestAccountAdminAddYouTubeWithoutYtdlp covers the adds without yt-dlp: each fails with the
// reason before anything is recorded or asked of Google.
func TestAccountAdminAddYouTubeWithoutYtdlp(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{})
	f.admin.videos.find = noYtdlp
	ctx := t.Context()

	_, err := f.admin.AddYouTube(ctx)
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	_, err = f.admin.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: ""})
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	_, err = f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	all, err := accounts.List(ctx, f.admin.db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, f.api.Calls())
}

// TestAccountAdminYouTubeGoogle covers a Google account from the add flow to signing in again: the
// sign-in starts once the secrets store is open, the approval adds the source with its client and
// refresh token in the store, the source lists the library through the API, and signing in again
// keeps the source's key and builds it anew. A second source adds the Google account with
// Brave's cookies beside it.
func TestAccountAdminYouTubeGoogle(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{Channel: "nick", Playlists: 1})
	ctx := t.Context()

	link, err := f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	assert.Equal(t, googletest.UserCode, link.Code())

	src, err := f.admin.AddYouTubeGoogle(ctx, link, nil)
	require.NoError(t, err)
	require.NoError(t, src.Err)
	assert.Equal(t, youtubeDisplay, src.Name)
	assert.True(t, holds(t, f.registry, src.Key))
	assert.Len(t, f.creds.Items(), 3, "the client ID, the client secret and the refresh token")

	browser, ok := src.Browser.(sources.PlaylistBrowser)
	require.True(t, ok)

	page, err := browser.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total)

	again, err := f.admin.StartYouTubeAgain(ctx, src.Key)
	require.NoError(t, err)

	relinked, err := f.admin.RelinkYouTube(ctx, src.Key, again)
	require.NoError(t, err)
	assert.Equal(t, src.Key, relinked.Key)
	assert.NotSame(t, src.Searcher, relinked.Searcher, "the source is built anew")
	assert.True(t, holds(t, f.registry, relinked.Key))

	link, err = f.admin.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	both, err := f.admin.AddYouTubeGoogle(ctx, link, &browsers.Cookies{Browser: "brave", Profile: ""})
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", both.Name)
	assert.Equal(t, "cookies from Brave · Google account · nick", loginOfSource(t, &both))
}

// TestAccountAdminYouTubeGoogleNoStore covers a Google sign-in while no secrets store opens: it
// fails before Google is asked for a code.
func TestAccountAdminYouTubeGoogleNoStore(t *testing.T) {
	t.Parallel()

	f := newYouTubeAdmin(t, &googletest.Options{})
	f.admin.creds = secrets.NewHolder(nil, func(context.Context) (secrets.Store, error) {
		return nil, secrets.ErrUnavailable
	}, nil)

	_, err := f.admin.StartYouTube(t.Context(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Empty(t, f.api.Calls())

	_, err = f.admin.StartYouTubeAgain(t.Context(), "youtube:1")
	require.ErrorIs(t, err, secrets.ErrUnavailable)
}

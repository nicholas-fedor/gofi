// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// managerFixture holds a manager of the YouTube sources and what it reaches.
type managerFixture struct {
	// manager is the manager.
	manager *Manager
	// api is the fake Google.
	api *googletest.Fake
	// creds is the secrets store.
	creds *secretstest.Memory
	// registry receives the sources.
	registry *sources.Registry
	// links holds the source that plays links.
	links *LinkHolder
	// db is the database.
	db *store.Store
}

// newManagerFixture returns a manager of the YouTube sources over a fresh database, a yt-dlp the
// tests never run, and a fake Google made with opts, whose sign-ins it checks every millisecond.
//
// Parameters:
//   - t: the test.
//   - opts: the fake Google's account.
//
// Returns:
//   - *managerFixture: the fixture.
func newManagerFixture(t *testing.T, opts *googletest.Options) *managerFixture {
	t.Helper()

	f := &managerFixture{
		manager: nil, api: googletest.New(t, opts), creds: secretstest.NewMemory(), registry: sources.NewRegistry(),
		links: NewLinkHolder(), db: openDB(t),
	}
	f.manager = f.with(secrets.NewHolder(f.creds, nil, nil), anyYtdlp)

	return f
}

// with returns a manager over the fixture's database, registry and links with creds and find
// in place of the fixture's own.
//
// Parameters:
//   - creds: holds the secrets store.
//   - find: looks for yt-dlp.
//
// Returns:
//   - *Manager: the manager.
func (f *managerFixture) with(creds *secrets.Holder, find func() (*ytdlp.Runner, error)) *Manager {
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: f.registry, Queue: nil, Creds: creds, HTTP: f.api.Client(),
		DB: f.db, Settings: settings.New(f.db, settings.Builtin()), Connector: accounts.NewConnector(nil),
	})

	return NewManager(accts, &ManagerOptions{
		Find: find, Probe: func(context.Context) ytdlp.Toolchain { return ytdlp.Toolchain{} }, Links: f.links,
		Poll: time.Millisecond,
	})
}

// noYtdlp finds no yt-dlp, as on a system without it.
//
// Returns:
//   - *ytdlp.Runner: nil.
//   - error: [ytdlp.ErrNoYtdlp].
func noYtdlp() (*ytdlp.Runner, error) {
	return nil, ytdlp.ErrNoYtdlp
}

// anyYtdlp finds a yt-dlp that the tests never run, since they ask nothing of it.
//
// Returns:
//   - *ytdlp.Runner: nil.
//   - error: nil.
func anyYtdlp() (*ytdlp.Runner, error) {
	return nil, nil //nolint:nilnil // A source built on no runner runs nothing, which these tests need.
}

// holds reports whether registry opens the items of the source with key.
//
// Parameters:
//   - t: the test.
//   - registry: the registry.
//   - key: the source's key.
//
// Returns:
//   - bool: whether a source is registered under key.
func holds(t *testing.T, registry *sources.Registry, key string) bool {
	t.Helper()

	_, err := open.New(registry, nil, nil).Open(t.Context(), &playback.Item{Source: key, Ref: ""})

	return !errors.Is(err, sources.ErrUnknownSource)
}

// summaryOf returns the summary of the sign-in a connection's source reaches its account with.
//
// Parameters:
//   - t: the test.
//   - conn: the connection.
//
// Returns:
//   - string: the summary, such as cookies from Brave.
func summaryOf(t *testing.T, conn *Connection) string {
	t.Helper()

	require.NotNil(t, conn.Source)

	login := conn.Source.Login()

	return login.Summary()
}

// TestManagerAddYouTube covers adding a source with no account and one with a browser's cookies:
// each named after the first free YouTube name, registered, keeping no credentials, the first
// one playing links.
func TestManagerAddYouTube(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	ctx := t.Context()

	_, err := accounts.Add(ctx, f.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: Home, InSearch: true,
	}, nil)
	require.NoError(t, err)

	anon, err := f.manager.AddYouTube(ctx)
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", anon.Acct.Name, "youtube is taken in another case")
	assert.True(t, holds(t, f.registry, anon.Acct.Key()))
	assert.Same(t, anon.Source, f.links.current())

	cookies, err := f.manager.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: "work"})
	require.NoError(t, err)
	assert.Equal(t, "YouTube-3", cookies.Acct.Name)
	assert.True(t, holds(t, f.registry, cookies.Acct.Key()))
	assert.Same(t, anon.Source, f.links.current(), "the first source added keeps the links")
	assert.Equal(t, "cookies from Firefox (work)", summaryOf(t, &cookies))
	assert.Empty(t, f.creds.Items(), "neither keeps credentials")
	assert.Equal(t, ytdlp.Toolchain{}, f.manager.ProbeYouTube(ctx))
}

// TestManagerAddYouTubeWithoutYtdlp covers every add failing before it records anything or calls
// Google when yt-dlp is not installed.
func TestManagerAddYouTubeWithoutYtdlp(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	manager := f.with(secrets.NewHolder(f.creds, nil, nil), noYtdlp)
	ctx := t.Context()

	_, err := manager.AddYouTube(ctx)
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	_, err = manager.AddYouTubeCookies(ctx, browsers.Cookies{Browser: "firefox", Profile: ""})
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	_, err = manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, ytdlp.ErrNoYtdlp)

	all, err := accounts.List(ctx, f.db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, f.api.Calls())
}

// TestManagerYouTubeGoogle covers a Google sign-in that adds a source whose library comes through
// the API, with the client and the refresh token in the secrets store, signing in to it again,
// which builds it anew under its key, and a second source with a browser's cookies beside the
// Google account.
func TestManagerYouTubeGoogle(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick", Playlists: 1})
	ctx := t.Context()

	link, err := f.manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)
	assert.Equal(t, googletest.UserCode, link.Code())

	conn, err := f.manager.AddYouTubeGoogle(ctx, link, nil)
	require.NoError(t, err)
	require.NoError(t, conn.Err)
	assert.Equal(t, Name, conn.Acct.Name)
	assert.True(t, holds(t, f.registry, conn.Acct.Key()))
	assert.Len(t, f.creds.Items(), 3, "the client ID, the client secret and the refresh token")

	page, err := conn.Source.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total)

	key := conn.Acct.Key()

	again, err := f.manager.StartYouTubeAgain(ctx, key)
	require.NoError(t, err)

	relinked, err := f.manager.RelinkYouTube(ctx, key, again)
	require.NoError(t, err)
	assert.Equal(t, key, relinked.Acct.Key())
	assert.NotSame(t, conn.Source, relinked.Source, "the source is built anew")
	assert.True(t, holds(t, f.registry, key))

	link, err = f.manager.StartYouTube(ctx, secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	both, err := f.manager.AddYouTubeGoogle(ctx, link, &browsers.Cookies{Browser: "brave", Profile: ""})
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", both.Acct.Name)
	assert.Equal(t, "cookies from Brave · Google account · nick", summaryOf(t, &both))
}

// TestManagerYouTubeGoogleNoStore covers the Google sign-ins failing before they call Google when
// the secrets store cannot be opened.
func TestManagerYouTubeGoogleNoStore(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	manager := f.with(secrets.NewHolder(nil, func(context.Context) (secrets.Store, error) {
		return nil, secrets.ErrUnavailable
	}, nil), anyYtdlp)

	_, err := manager.StartYouTube(t.Context(), secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Empty(t, f.api.Calls())

	_, err = manager.StartYouTubeAgain(t.Context(), "youtube:1")
	require.ErrorIs(t, err, secrets.ErrUnavailable)
}

// TestManagerFoundBrowsers covers listing every browser yt-dlp reads cookies from, none of them
// found under the test's home.
func TestManagerFoundBrowsers(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})

	found, err := f.manager.FoundBrowsers(t.Context())
	require.NoError(t, err)
	assert.Len(t, found, len(browsers.Names())+len(browsers.Forks()))

	for _, each := range found {
		assert.False(t, each.Found, each.Browser)
	}
}

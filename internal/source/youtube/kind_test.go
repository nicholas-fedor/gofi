// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// managerFixture holds an accounts manager of YouTube sources and what it reaches.
type managerFixture struct {
	// manager is the manager.
	manager *manager.Manager
	// api is the fake Google.
	api *googletest.Fake
	// creds is the secrets store.
	creds *secretstest.Memory
	// registry receives the sources.
	registry *source.Registry
	// db is the database.
	db *store.Store
}

// newManagerFixture returns an accounts manager of YouTube sources over a fresh database, a
// yt-dlp the tests never run, and a fake Google made with opts. The manager checks the fake's
// sign-ins once a second, as the fake asks, so the tests that wait for one run in a synctest
// bubble, whose clock skips the waits.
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
		manager: nil, api: googletest.New(t, opts), creds: secretstest.NewMemory(), registry: source.NewRegistry(),
		db: openDB(t),
	}
	f.manager = f.with(secrets.NewHolder(f.creds, nil, nil), readyYtdlp(t))

	return f
}

// with returns a manager over the fixture's database and registry with creds and find
// in place of the fixture's own.
//
// Parameters:
//   - creds: holds the secrets store.
//   - find: looks for yt-dlp.
//
// Returns:
//   - *manager.Manager: the manager.
func (f *managerFixture) with(creds *secrets.Holder, find func() (*ytdlp.Runner, error)) *manager.Manager {
	return manager.New(&manager.Options{
		Registry: f.registry, Removed: nil, Creds: creds, HTTP: f.api.Client(),
		DB: f.db, Settings: settings.New(f.db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{
			accounts.KindYouTube: Kind{Find: find, Ends: Endpoints{}},
		},
	})
}

// add adds a source with method and in through the fixture's manager.
//
// Parameters:
//   - t: the test.
//   - method: the sign-in method.
//   - in: what the user gave.
//
// Returns:
//   - source.Connection: the source.
func (f *managerFixture) add(t *testing.T, method string, in *signin.Inputs) source.Connection {
	t.Helper()

	flow, err := f.manager.Begin(t.Context(), accounts.KindYouTube, method, in)
	require.NoError(t, err)

	conn, _, err := f.manager.Add(t.Context(), accounts.KindYouTube, "", flow)
	require.NoError(t, err)
	require.NoError(t, conn.Err)

	return conn
}

// summaryOf returns the summary of how the stored source with key reaches its account.
//
// Parameters:
//   - t: the test.
//   - key: the source's key.
//
// Returns:
//   - string: the summary, such as cookies from Brave.
func (f *managerFixture) summaryOf(t *testing.T, key string) string {
	t.Helper()

	acct, err := f.manager.ByKey(t.Context(), key)
	require.NoError(t, err)

	login, err := youtubelogin.Of(&acct)
	require.NoError(t, err)

	return login.Summary()
}

// noYtdlp finds no yt-dlp, as on a system without it.
//
// Returns:
//   - *ytdlp.Runner: nil.
//   - error: [toolchain.ErrNoYtdlp].
func noYtdlp() (*ytdlp.Runner, error) {
	return nil, toolchain.ErrNoYtdlp
}

// anyYtdlp finds a yt-dlp that the tests never run, since they ask nothing of it.
//
// Returns:
//   - *ytdlp.Runner: nil.
//   - error: nil.
func anyYtdlp() (*ytdlp.Runner, error) {
	return nil, nil //nolint:nilnil // A source built on no runner runs nothing, which these tests need.
}

// readyYtdlp finds a yt-dlp that answers its version alone, as an add checks it, and that the
// tests ask nothing more of.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func() (*ytdlp.Runner, error): finds the fake.
func readyYtdlp(t *testing.T) func() (*ytdlp.Runner, error) {
	t.Helper()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	return func() (*ytdlp.Runner, error) { return yt.Runner(), nil }
}

// cookieInputs returns the inputs that name a browser and its profile.
//
// Parameters:
//   - browser: the browser, or "" for none.
//   - profile: the profile.
//
// Returns:
//   - *signin.Inputs: the inputs.
func cookieInputs(browser, profile string) *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: browser, youtubelogin.FieldProfile: profile}, Secrets: nil}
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
func holds(t *testing.T, registry *source.Registry, key string) bool {
	t.Helper()

	_, err := open.New(registry, nil, nil).Open(t.Context(), &queue.Item{Source: key, Ref: ""})

	return !errors.Is(err, source.ErrUnknownSource)
}

// TestKindAdd covers adding a source with no account and one with a browser's cookies, with no
// secrets store to open. Each is named after the first free YouTube name and registered. Each
// keeps no credentials and reads the links the user names.
func TestKindAdd(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	ctx := t.Context()
	f.manager = f.with(secrets.NewHolder(nil, nil, nil), readyYtdlp(t))

	_, err := accounts.Add(ctx, f.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: links.Home, InSearch: true,
	}, nil)
	require.NoError(t, err)

	anon := f.add(t, signin.MethodNone, cookieInputs("firefox", ""))
	assert.Equal(t, "YouTube-2", anon.Name, "youtube is taken in another case")
	assert.True(t, holds(t, f.registry, anon.Key))
	assert.Same(t, anon.Browser, anon.Link, "the source reads links")
	assert.True(t, anon.PlaylistsOnly)
	assert.Equal(t, "no account", f.summaryOf(t, anon.Key), "no account reads no cookies")

	cookies := f.add(t, signin.MethodCookies, cookieInputs("firefox", "work"))
	assert.Equal(t, "YouTube-3", cookies.Name)
	assert.True(t, holds(t, f.registry, cookies.Key))
	assert.Equal(t, "cookies from Firefox (work)", f.summaryOf(t, cookies.Key))
	assert.NotNil(t, cookies.Link)
	assert.Empty(t, f.creds.Items(), "neither keeps credentials")
}

// TestKindBeginRefusals covers the sign-ins a YouTube source cannot begin: cookies with no
// browser or one gofi does not read, and a method it does not offer.
func TestKindBeginRefusals(t *testing.T) {
	t.Parallel()

	none := &signin.Inputs{Text: nil, Secrets: nil}

	// tests lists each method, what it gives, and why it cannot begin.
	tests := []struct {
		// in is what the user gave.
		in *signin.Inputs
		// want is the reason.
		want error
		// name names the case.
		name string
		// method is the sign-in method.
		method string
	}{
		{name: "no browser", method: signin.MethodCookies, in: none, want: browsers.ErrUnknown},
		{name: "unknown browser", method: signin.MethodCookies, in: cookieInputs("netscape", ""), want: browsers.ErrUnknown},
		{name: "fork path", method: signin.MethodCookies, in: cookieInputs("zen", "/x/.zen/a"), want: browsers.ErrForkProfilePath},
		{name: "unknown method", method: "oauth", in: none, want: signin.ErrUnknownMethod},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Kind{}.Begin(t.Context(), tt.method, tt.in, nil, nil, nil)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestKindWithoutYtdlp covers an add being refused before it asks anything, signs in, records
// anything or calls Google when yt-dlp is not installed. It also covers a source of an account whose yt-dlp is
// missing. That source fails with the reason, plays nothing and reads no links.
func TestKindWithoutYtdlp(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	manager := f.with(secrets.NewHolder(f.creds, nil, nil), noYtdlp)
	ctx := t.Context()

	_, err := manager.CheckNew(ctx, accounts.KindYouTube, "")
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	all, err := accounts.List(ctx, f.db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, f.api.Calls())

	acct := cookieAccount()
	kind := Kind{Find: noYtdlp, Ends: Endpoints{}}

	conn := kind.Connect(ctx, &acct, nil, nil)
	require.ErrorIs(t, conn.Err, toolchain.ErrNoYtdlp)
	assert.Equal(t, source.StatusOffline, conn.Status)
	assert.Nil(t, conn.Open)
	assert.Nil(t, conn.Link)

	_, err = conn.Lists.Playlists(ctx, sourcesQuery())
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp, "the source still lists, failing with the reason")

	_, err = kind.Check(ctx, &acct, nil, nil, nil)
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
}

// TestKindConnectGoogle covers the source of a Google account whose sign-in cannot be read, with
// no secrets store or with the refresh token lost. That source asks to sign in again. The test
// also covers the check of one that signs in, which names yt-dlp, the account and its playlists,
// and its source, which offers the orders a Google account's playlists list in.
func TestKindConnectGoogle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})
	acct := googleAccount()

	lost := secretstest.NewMemory()
	require.NoError(t, lost.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, signin.FieldClientID): secrets.New(googletest.ClientID)}))

	for name, creds := range map[string]secrets.Store{"no store": nil, "lost token": lost} {
		conn := Kind{Find: anyYtdlp, Ends: Endpoints{}}.Connect(ctx, &acct, creds, api.Client())
		require.Error(t, conn.Err, name)
		assert.Equal(t, source.StatusSignIn, conn.Status, name)
	}

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})
	kind := Kind{Find: func() (*ytdlp.Runner, error) { return yt.Runner(), nil }, Ends: Endpoints{}}

	checked, err := kind.Check(ctx, &acct, nil, googleStore(t, &acct), api.Client())
	require.NoError(t, err)
	assert.Equal(t, "yt-dlp 2026.08.19, Google account · nick, 4 playlists", checked.Summary)

	conn := kind.Connect(ctx, &acct, googleStore(t, &acct), api.Client())
	require.NoError(t, conn.Err)
	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks},
		conn.PlaylistSorts, "a Google account's playlists list by their videos too")
}

// TestKindEdit covers editing a source with no account through the manager:
//   - to a browser's cookies and a new name.
//   - to a Google account it keeps no sign-in for, which fails.
//   - adding cookies beside a Google sign-in.
//   - back to no account, which keeps the Google sign-in unused.
//
// A key no source has fails.
func TestKindEdit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
		ctx := t.Context()
		key := f.add(t, signin.MethodNone, cookieInputs("", "")).Key

		edited, err := f.manager.Edit(ctx, key, "Tubes", "", cookieInputs("brave", ""))
		require.NoError(t, err)
		assert.Equal(t, key, edited.Key)
		assert.Equal(t, "Tubes", edited.Name)
		assert.Equal(t, "cookies from Brave", f.summaryOf(t, key))
		assert.True(t, holds(t, f.registry, key))

		on := &signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil}

		_, err = f.manager.Edit(ctx, key, "Tubes", "", on)
		require.ErrorIs(t, err, ErrGoogleLink)

		signInAgain(t, f, key, clientInputs())
		assert.Equal(t, "cookies from Brave · Google account · nick", f.summaryOf(t, key), "the cookies stay")

		zen := cookieInputs("zen", "")
		zen.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn

		_, err = f.manager.Edit(ctx, key, "Ours", "", zen)
		require.NoError(t, err)
		assert.Equal(t, "cookies from Zen · Google account · nick", f.summaryOf(t, key))
		assert.Len(t, f.creds.Items(), 3, "keeping the Google account keeps its credentials")

		off := cookieInputs("", "")
		off.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOff

		_, err = f.manager.Edit(ctx, key, "Ours", "", off)
		require.NoError(t, err)
		assert.Equal(t, "no account", f.summaryOf(t, key))
		assert.Len(t, f.creds.Items(), 3, "no account keeps the Google sign-in, unused")

		_, err = f.manager.Edit(ctx, "youtube:99", "Ours", "", zen)
		require.ErrorIs(t, err, accounts.ErrNoAccount)
	})
}

// TestKindRevise covers working out how a source reaches the account after an edit. A way the
// edit names turns on, off or to another browser. A way it leaves out stays, and so does the
// channel. An account whose recorded sign-in gofi cannot read starts from none. A Google account
// the source keeps no credentials for cannot turn on.
func TestKindRevise(t *testing.T) {
	t.Parallel()

	both := map[string]string{"mode": "cookies+google", "browser": "brave"}

	// tests lists each account, edit, and the sign-in it leaves.
	tests := []struct {
		// extra is what the account records of its sign-in.
		extra map[string]string
		// text is what the edit gives.
		text map[string]string
		// want is what the account records after the edit.
		want map[string]string
		// name names the case.
		name string
	}{
		{name: "nothing named", extra: both, text: nil, want: both},
		{
			name: "new browser", extra: both, text: map[string]string{youtubelogin.FieldBrowser: "zen", youtubelogin.FieldProfile: "Work"},
			want: map[string]string{"mode": "cookies+google", "browser": "zen", "profile": "Work"},
		},
		{name: "drop cookies", extra: both, text: map[string]string{youtubelogin.FieldBrowser: ""}, want: map[string]string{"mode": "google"}},
		{
			name: "google off", extra: both, text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOff},
			want: map[string]string{"mode": "cookies", "browser": "brave"},
		},
		{
			name: "google on", extra: map[string]string{"mode": "cookies", "browser": "brave"},
			text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, want: both,
		},
		{name: "unreadable", extra: map[string]string{"mode": "smoke"}, text: nil, want: map[string]string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			acct := googleAccount()
			acct.Extra = tt.extra

			got, err := Kind{}.Revise(&acct, &signin.Inputs{Text: tt.text, Secrets: nil})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Extra)
			assert.Equal(t, acct.User, got.User, "the channel stays")
			assert.Equal(t, acct.ID, got.ID)
		})
	}

	acct := cookieAccount()

	_, err := Kind{}.Revise(&acct, &signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil})
	require.ErrorIs(t, err, ErrGoogleLink)

	_, err = Kind{}.Revise(&acct, cookieInputs("netscape", ""))
	require.ErrorIs(t, err, browsers.ErrUnknown)
}

// TestCookiesOfNone covers the inputs that read no cookies, as the kind's contract builds them.
// A sign-in reads them as no browser.
func TestCookiesOfNone(t *testing.T) {
	t.Parallel()

	cookies, err := cookiesOf(nil, youtubelogin.CookiesInputs(nil))
	require.NoError(t, err)
	assert.Nil(t, cookies, "an empty browser reads no cookies")
}

// TestMethods covers the sign-in methods the kind declares. Begin starts each with the fields it
// declares, and refuses a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{youtubelogin.FieldBrowser: "firefox"}
	given := map[string]secrets.Secret{signin.FieldClientID: secrets.New("id"), signin.FieldClientSecret: secrets.New("secret")}
	kind := Kind{Find: nil, Ends: Endpoints{Google: "", LoopbackMedia: false}}
	methods := kind.Methods()

	assert.Equal(t, []string{signin.MethodNone, signin.MethodCookies, signin.MethodGoogle}, methodNames(methods))

	for i := range methods {
		flow, err := kind.Begin(
			t.Context(), methods[i].Name, methods[i].Inputs(values, given), nil, nil, nil,
		)
		require.NoError(t, err, methods[i].Name)
		require.NoError(t, flow.Close())
	}

	_, err := kind.Begin(t.Context(), "nothing", &signin.Inputs{Text: nil, Secrets: nil}, nil, nil, nil)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// methodNames returns the names of methods, in order.
//
// Parameters:
//   - methods: the methods.
//
// Returns:
//   - []string: the names.
func methodNames(methods []signin.Method) []string {
	names := make([]string, 0, len(methods))
	for i := range methods {
		names = append(names, methods[i].Name)
	}

	return names
}

// TestReviseForgottenGoogle covers a source whose Google account, signed in through the device
// flow, is forgotten through an edit, which deletes its client and refresh token. The source keeps
// its ID and key, so its queued and playlist entries stay its own. Its Google account cannot turn
// on again without a sign-in.
func TestReviseForgottenGoogle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
		ctx := t.Context()
		key := f.add(t, signin.MethodCookies, cookieInputs("firefox", "")).Key

		signInAgain(t, f, key, clientInputs())

		acct, err := f.manager.ByKey(ctx, key)
		require.NoError(t, err)
		assert.True(t, youtubelogin.KeepsGoogle(&acct))

		forget := cookieInputs("firefox", "")
		forget.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleForget

		_, err = f.manager.Edit(ctx, key, acct.Name, signin.MethodNone, forget)
		require.NoError(t, err)

		back, err := f.manager.ByKey(ctx, key)
		require.NoError(t, err)
		assertLogin(t, &back, "cookies from Firefox")
		assert.Empty(t, back.Fields, "forgetting deletes the client and the refresh token")
		assert.Empty(t, f.creds.Items())

		_, err = Kind{}.Revise(&back, cookieInputs("firefox", ""))
		require.NoError(t, err)

		on := cookieInputs("firefox", "")
		on.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn

		_, err = Kind{}.Revise(&back, on)
		require.ErrorIs(t, err, ErrGoogleLink, "a forgotten Google account signs in again")

		found, err := f.manager.ByKey(ctx, key)
		require.NoError(t, err)
		assert.Equal(t, acct.ID, found.ID)
	})
}

// assertLogin checks how an account reads back.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//   - summary: its sign-in's summary.
func assertLogin(t *testing.T, acct *accounts.Account, summary string) {
	t.Helper()

	login, err := youtubelogin.Of(acct)
	require.NoError(t, err)
	assert.Equal(t, summary, login.Summary())
}

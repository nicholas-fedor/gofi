// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"net/http"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/catalog"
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
	// manager is the manager under test.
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

// newManagerFixture returns an accounts manager of YouTube sources over a fresh database, a yt-dlp
// the tests never run, and a fake Google made with opts.
//
// The manager checks the fake's sign-ins once a second, so the tests that wait for one run in a
// synctest bubble, whose clock skips the waits.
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
	f.manager = f.with(secrets.NewHolder(f.creds, nil, nil), ytdlptest.New(t, workingRules(t)...).Runner())

	return f
}

// with returns a manager over the fixture's database and registry, with a secrets holder and a
// yt-dlp in place of the fixture's own.
//
// Parameters:
//   - creds: holds the secrets store.
//   - runner: runs yt-dlp.
//
// Returns:
//   - *manager.Manager: the manager.
func (f *managerFixture) with(creds *secrets.Holder, runner *ytdlp.Runner) *manager.Manager {
	return manager.New(&manager.Options{
		Registry: f.registry, Removed: nil, Creds: creds, HTTP: f.api.Client(),
		DB: f.db, Settings: settings.New(f.db, settings.Builtin()),
		Kinds: map[string]accounts.Kind{
			accounts.KindYouTube: Kind{Ytdlp: runner, Ends: Endpoints{}},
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

	_, err := registry.Lookup(key)

	return err == nil
}

// TestKindAdd covers adding a source with no account and one with a browser's cookies, with no
// secrets store to open. Each is named after the first free YouTube name and registered. Each keeps
// no credentials and reads the links the user names.
func TestKindAdd(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	f.manager = f.with(secrets.NewHolder(nil, nil, nil), ytdlptest.New(t, workingRules(t)...).Runner())

	accountstest.Add(t, f.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: links.Home, InSearch: true,
	}, nil)

	anon := f.add(t, signin.MethodNone, cookieInputs("firefox", ""))
	assert.Equal(t, "YouTube-2", anon.Name, "youtube is taken in another case")
	assert.True(t, holds(t, f.registry, anon.Key))
	assert.NotNil(t, anon.Link, "the source reads links")
	assert.True(t, anon.PlaylistsOnly)
	assert.Equal(t, "no account", f.summaryOf(t, anon.Key), "no account reads no cookies")

	cookies := f.add(t, signin.MethodCookies, cookieInputs("firefox", "work"))
	assert.Equal(t, "YouTube-3", cookies.Name)
	assert.True(t, holds(t, f.registry, cookies.Key))
	assert.Equal(t, "cookies from Firefox (work)", f.summaryOf(t, cookies.Key))
	assert.NotNil(t, cookies.Link)
	assert.Empty(t, f.creds.Items(), "neither keeps credentials")
}

// TestKindBeginRefusals covers the sign-ins a YouTube source cannot begin. Those are cookies with
// no browser or one gofi does not read, and a method it does not offer.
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
		{name: "unknown method", method: "oauth", in: none, want: signin.ErrUnknownMethod},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Kind{}.Begin(t.Context(), tt.method, tt.in, nil, nil, nil)
			require.ErrorIs(t, err, tt.want)
		})
	}

	t.Run("fork path", func(t *testing.T) {
		t.Parallel()

		_, err := Kind{}.Begin(t.Context(), signin.MethodCookies, cookieInputs("zen", "/x/.zen/a"), nil, nil, nil)
		require.EqualError(t, err, "a Firefox fork's profile is a name its profiles.ini gives, not a path")
	})
}

// TestKindWithoutYtdlp covers a computer without yt-dlp. A source of an anonymous viewer is added and
// tested, and it plays, lists, and searches through YouTube itself. A source that reads browser cookies
// stays usable where it can, and its check says what is missing.
func TestKindWithoutYtdlp(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api, media := youtubetest.NewAPI(t, answerAsked(1<<10)), youtubetest.NewMedia(t, make([]byte, 1<<10))
	kind := Kind{Ytdlp: ytdlptest.Missing(), Ends: Endpoints{YouTube: api.URL(), Google: "", LoopbackMedia: false}}
	plain := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt", URL: links.Home}

	conn := kind.Connect(ctx, &plain, nil, testClient(t, media))
	require.NoError(t, conn.Err)
	assert.Equal(t, source.StatusUnchecked, conn.Status)

	found, err := conn.Searcher.Search(ctx, "night drive", catalog.KindAll, 5)
	require.NoError(t, err)
	assert.Len(t, found.Tracks, 2)

	stream, err := conn.Open.Open(ctx, askedVideo)
	require.NoError(t, err)
	require.NoError(t, stream.Body.Close())

	cookies := cookieAccount()

	conn = kind.Connect(ctx, &cookies, nil, testClient(t, media))
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Open)

	_, err = conn.Lists.Playlists(ctx, sourcesQuery())
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)

	_, err = kind.Check(ctx, &cookies, nil, nil, testClient(t, media))
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
}

// TestKindConnectGoogle covers the source of a Google account whose sign-in cannot be read, with no
// secrets store or with the refresh token lost.
//
// That source asks to sign in again. The test also covers the check of one that signs in and its
// source, which reports yt-dlp, the account, and its playlists. The source offers the orders a
// Google account's playlists list in.
func TestKindConnectGoogle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})
	acct := googleAccount()

	lost := secretstest.NewMemory()
	require.NoError(t, lost.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, signin.FieldClientID): secrets.New(googletest.ClientID)}))

	for name, creds := range map[string]secrets.Store{"no store": nil, "lost token": lost} {
		conn := Kind{Ytdlp: ytdlptest.Missing(), Ends: Endpoints{}}.Connect(ctx, &acct, creds, api.Client())
		require.Error(t, conn.Err, name)
		assert.Equal(t, source.StatusSignIn, conn.Status, name)
	}

	kind := Kind{Ytdlp: ytdlptest.New(t, workingRules(t)...).Runner(), Ends: Endpoints{}}

	found, err := kind.Check(ctx, &acct, nil, googleStore(t, &acct), api.Client())
	require.NoError(t, err)
	assert.Equal(t, "only through yt-dlp 2026.08.19, Google account · nick, 4 playlists", found.Summary)

	conn := kind.Connect(ctx, &acct, googleStore(t, &acct), api.Client())
	require.NoError(t, conn.Err)
	assert.Equal(t, []catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName, catalog.PlaylistTracks},
		conn.PlaylistSorts, "a Google account's playlists list by their videos too")
}

// TestKindKeepsListings covers a playlist that opens again. Its videos come from memory, and from
// YouTube again after a refresh.
func TestKindKeepsListings(t *testing.T) {
	t.Parallel()

	api := youtubetest.NewAPI(t, answerAsked(0))
	acct := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt", URL: links.Home}
	kind := Kind{Ytdlp: ytdlptest.Missing(), Ends: Endpoints{YouTube: api.URL(), Google: "", LoopbackMedia: false}}

	conn := kind.Connect(t.Context(), &acct, nil, &http.Client{})
	require.NoError(t, conn.Err)

	for range 2 {
		tracks, err := conn.Lists.PlaylistTracks(t.Context(), askedList)
		require.NoError(t, err)
		assert.Equal(t, []string{askedVideo, "fakeVideo02"}, trackRefs(tracks))
	}

	assert.Len(t, api.Requests(), 1)

	conn.Refresh()

	_, err := conn.Lists.PlaylistTracks(t.Context(), askedList)
	require.NoError(t, err)
	assert.Len(t, api.Requests(), 2)
}

// TestKindKeepsPlaylists covers the playlists of an account in a second order and in that order run the
// other way. gofi sorts both from the listing it read before. A refresh reads the listing again.
func TestKindKeepsPlaylists(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})
	acct := googleAccount()

	conn := Kind{Ytdlp: ytdlptest.Missing(), Ends: Endpoints{}}.Connect(t.Context(), &acct, googleStore(t, &acct), api.Client())
	require.NoError(t, conn.Err)

	list := func(order catalog.PlaylistSort, reversed bool) []catalog.Playlist {
		page, err := conn.Lists.Playlists(t.Context(), catalog.PlaylistQuery{
			Offset: 0, Limit: 50, Sort: order, Reversed: reversed,
		})
		require.NoError(t, err)
		assert.Equal(t, 4, page.Total)

		return page.Items
	}

	list(catalog.PlaylistSourceOrder, false)

	calls := len(api.Calls())

	list(catalog.PlaylistTracks, false)

	// Liked Music and Liked Videos stay first in every order.
	byName, reversed := list(catalog.PlaylistName, false), list(catalog.PlaylistName, true)
	slices.Reverse(reversed[2:])
	assert.Equal(t, byName, reversed)
	assert.Len(t, api.Calls(), calls)

	conn.Refresh()
	list(catalog.PlaylistName, false)
	assert.Greater(t, len(api.Calls()), calls)
}

// TestKindServiceStatus covers the status of YouTube's service, for each way a source lists its playlists.
// The playlists connect it. A search for albums, which YouTube has none of, tells nothing. The playlists of a
// source without an account, which has none, tell nothing either.
func TestKindServiceStatus(t *testing.T) {
	t.Parallel()

	google, cookies, plain := googleAccount(), cookieAccount(), cookieAccount()
	plain.Extra = nil

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")})
	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 2})

	// tests lists the accounts and the status their playlists give.
	tests := []struct {
		// client sends the source's requests.
		client *http.Client
		// name names the case.
		name string
		// acct is the account.
		acct accounts.Account
		// want is the status.
		want source.Status
	}{
		{name: "a Google account", acct: google, client: api.Client(), want: source.StatusConnected},
		{name: "cookies, through yt-dlp", acct: cookies, client: youtubetest.Offline(), want: source.StatusConnected},
		{name: "no account", acct: plain, client: youtubetest.Offline(), want: source.StatusUnchecked},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			kind := Kind{Ytdlp: yt.Runner(), Ends: Endpoints{}}

			conn := kind.Connect(t.Context(), &tt.acct, googleStore(t, &google), tt.client)
			require.NoError(t, conn.Err)

			_, err := conn.Searcher.Search(t.Context(), "night drive", catalog.KindAlbums, 10)
			require.NoError(t, err)
			assert.Equal(t, source.StatusUnchecked, conn.ServiceStatus())

			_, err = conn.Lists.Playlists(t.Context(), sourcesQuery())
			require.NoError(t, err)
			assert.Equal(t, tt.want, conn.ServiceStatus())
		})
	}
}

// TestKindChecksAgain covers the check of a source that keeps its account's playlists. The check lists them
// again, so it tells of an account that has to sign in again since. The Playlists view takes what the check
// listed.
func TestKindChecksAgain(t *testing.T) {
	t.Parallel()

	api, media := playingAPI(t, ""), youtubetest.NewMedia(t, make([]byte, playedSize))
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")})
	kind := Kind{Ytdlp: yt.Runner(), Ends: Endpoints{YouTube: api.URL(), Google: "", LoopbackMedia: false}}
	acct := cookieAccount()

	conn := kind.Connect(t.Context(), &acct, nil, testClient(t, media))
	require.NoError(t, conn.Err)

	list := func(order catalog.PlaylistSort) {
		_, err := conn.Lists.Playlists(t.Context(), catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: order})
		require.NoError(t, err)
	}

	list(catalog.PlaylistSourceOrder)
	require.NoError(t, conn.Check(t.Context()))
	list(catalog.PlaylistName)

	assert.Len(t, yt.Runs(t), 2)
}

// TestKindReadsAgain covers Liked Music in memory when a check finds that the Data API has stopped listing it.
// Its videos then come through the browser cookies. A playlist the API still lists keeps its videos in memory.
func TestKindReadsAgain(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3})
	yt := ytdlptest.New(t, slices.Concat(workingRules(t), bothRules(t))...)
	acct := bothAccount()

	conn := Kind{Ytdlp: yt.Runner(), Ends: Endpoints{}}.Connect(t.Context(), &acct, googleStore(t, &acct), api.Client())
	require.NoError(t, conn.Err)

	// opened returns how many Data API calls and yt-dlp runs it takes to open a playlist.
	opened := func(ref string) [2]int {
		calls, runs := len(api.Calls()), len(yt.Runs(t))

		_, err := conn.Lists.PlaylistTracks(t.Context(), ref)
		require.NoError(t, err)

		return [2]int{len(api.Calls()) - calls, len(yt.Runs(t)) - runs}
	}

	_, err := conn.Lists.Playlists(t.Context(), sourcesQuery())
	require.NoError(t, err)

	for _, ref := range []string{links.LikedMusic, googletest.PlaylistID(0)} {
		assert.Equal(t, [2]int{2, 0}, opened(ref), "%s comes through the API", ref)
	}

	api.Change(func(opts *googletest.Options) { opts.NoLikedMusic = true })
	require.NoError(t, conn.Check(t.Context()))

	assert.Equal(t, [2]int{0, 1}, opened(links.LikedMusic), "Liked Music comes through the cookies")

	for _, ref := range []string{links.LikedMusic, googletest.PlaylistID(0)} {
		assert.Equal(t, [2]int{0, 0}, opened(ref), "%s comes from memory", ref)
	}
}

// TestKindEdit covers editing a source with no account through the manager:
//   - to a browser's cookies and a new name.
//   - to a Google account it keeps no sign-in for, which fails.
//   - adding cookies beside a Google sign-in.
//   - back to no account, which keeps the Google sign-in unused.
//
// Editing a key that belongs to no source fails.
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
		require.ErrorIs(t, err, errGoogleLink)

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

// TestKindRevise covers working out how a source signs in after an edit.
//
// A way the edit names turns on, off, or to another browser, and one it leaves out stays, as the
// channel does. An account whose recorded sign-in gofi cannot read starts from none. A Google
// account the source keeps no credentials for cannot turn on.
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

			got, err := Kind{Ytdlp: ytdlptest.New(t).Runner(), Ends: Endpoints{}}.Revise(&acct, &signin.Inputs{Text: tt.text, Secrets: nil})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Extra)
			assert.Equal(t, acct.User, got.User, "the channel stays")
			assert.Equal(t, acct.ID, got.ID)
		})
	}

	acct := cookieAccount()

	_, err := Kind{}.Revise(&acct, &signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil})
	require.ErrorIs(t, err, errGoogleLink)

	_, err = Kind{}.Revise(&acct, cookieInputs("netscape", ""))
	require.ErrorIs(t, err, browsers.ErrUnknown)
}

// TestCookiesOfNone covers the inputs that read no cookies, which a sign-in reads as no browser.
func TestCookiesOfNone(t *testing.T) {
	t.Parallel()

	cookies, err := Kind{}.cookiesOf(nil, youtubelogin.CookiesInputs(nil))
	require.NoError(t, err)
	assert.Nil(t, cookies, "an empty browser reads no cookies")
}

// TestMethods covers the sign-in methods the kind declares, each started by Begin with the fields
// it declares, and the refusal of a method the kind does not declare.
func TestMethods(t *testing.T) {
	t.Parallel()

	values := map[string]string{youtubelogin.FieldBrowser: "firefox"}
	given := map[string]secrets.Secret{signin.FieldClientID: secrets.New("id"), signin.FieldClientSecret: secrets.New("secret")}
	kind := Kind{Ytdlp: ytdlptest.New(t).Runner(), Ends: Endpoints{YouTube: "", Google: "", LoopbackMedia: false}}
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
// flow, is forgotten through an edit, which deletes its client and refresh token.
//
// The source keeps its ID and key, so its queued and playlist entries stay its own. Its Google
// account cannot turn on again without a sign-in.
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

		_, err = Kind{Ytdlp: ytdlptest.New(t).Runner(), Ends: Endpoints{}}.Revise(&back, cookieInputs("firefox", ""))
		require.NoError(t, err)

		on := cookieInputs("firefox", "")
		on.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn

		_, err = Kind{}.Revise(&back, on)
		require.ErrorIs(t, err, errGoogleLink, "a forgotten Google account signs in again")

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

// TestKindSameLibrary covers a YouTube source signed in to as another user, which gives the same library.
func TestKindSameLibrary(t *testing.T) {
	t.Parallel()

	assert.True(t, Kind{}.SameLibrary(&accounts.Account{User: "nick"}, &accounts.Account{User: "ann"}))
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// TestKindDeclaration covers what a YouTube source tells the frontends:
//   - its own name and its home.
//   - videos its users post.
//   - a secrets store it opens only for a Google sign-in.
//   - the page Google's code is entered at.
//   - the fields an edit changes.
//   - the credential items a Google sign-in keeps.
//
// The items' names must never change, or gofi could not read the credentials already stored.
func TestKindDeclaration(t *testing.T) {
	t.Parallel()

	decl := Kind{}.Declaration()

	assert.Equal(t, accounts.KindYouTube, decl.Name)
	assert.Equal(t, "YouTube", decl.DefaultName)
	assert.Equal(t, "https://www.youtube.com", decl.Home)
	assert.True(t, decl.PlaysVideos)
	assert.True(t, decl.UserPosted)
	assert.False(t, decl.Links())
	assert.True(t, decl.StoreOnSignIn)
	assert.False(t, decl.AddOpensStore())
	assert.False(t, decl.EditOpensStore())
	assert.Equal(t, []string{youtubelogin.FieldBrowser, youtubelogin.FieldGoogle, signin.MethodGoogle}, decl.EditFields)

	google, err := signin.MethodNamed(decl.Methods, signin.MethodGoogle)
	require.NoError(t, err)
	assert.Equal(t, "https://www.google.com/device", google.Page)
	assert.Equal(t, []string{"client-id", "client-secret", "refresh-token"}, youtubelogin.GoogleFields())
}

// TestKindNeedsYtdlp covers the cookies of a browser on a computer without yt-dlp, which alone reads them. A
// new source and an edit refuse them. A source that reads them already keeps them through an edit and a
// sign-in to a Google account.
func TestKindNeedsYtdlp(t *testing.T) {
	t.Parallel()

	missing := Kind{Ytdlp: ytdlptest.Missing(), Ends: Endpoints{}}
	firefox := cookieInputs("firefox", "")

	for _, method := range []string{signin.MethodCookies, signin.MethodGoogle} {
		_, err := missing.Begin(t.Context(), method, firefox, nil, nil, nil)
		require.ErrorIs(t, err, toolchain.ErrNoYtdlp, method)
		require.ErrorContains(t, err, "read browser cookies: yt-dlp is not installed", method)
	}

	plain := accounts.Account{Kind: accounts.KindYouTube, Name: "yt"}
	require.ErrorIs(t, missing.CheckEdit(&plain, firefox), toolchain.ErrNoYtdlp)

	_, err := missing.Revise(&plain, firefox)
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
	require.NoError(t, missing.CheckEdit(&plain, cookieInputs("", "")))

	reads := cookieAccount()
	require.NoError(t, missing.CheckEdit(&reads, cookieInputs("firefox", "work")), "the same browser and profile")
	require.NoError(t, missing.CheckEdit(&reads, &signin.Inputs{}))
	require.ErrorIs(t, missing.CheckEdit(&reads, cookieInputs("brave", "")), toolchain.ErrNoYtdlp)

	flow, err := missing.Begin(t.Context(), signin.MethodGoogle, clientInputs(), &reads, nil, nil)
	require.NoError(t, err)
	require.NoError(t, flow.Close())
}

// TestKindSummary covers how the sign-in of a new source describes the source, with the yt-dlp installed. A
// source with no account does without one, or with one that does not run. A source of a browser's cookies
// is refused with one that does not run.
func TestKindSummary(t *testing.T) {
	t.Parallel()

	broken := ytdlptest.New(t, ytdlptest.Rule{Match: "", Stderr: "ERROR: broken\n", Exit: 1}).Runner()
	working := ytdlptest.New(t, workingRules(t)...).Runner()

	// tests are the computer's yt-dlp and the sign-in with the summary, or "" for a refusal.
	for name, tt := range map[string]struct {
		runner  *ytdlp.Runner
		method  string
		browser string
		want    string
	}{
		"none":           {runner: working, method: signin.MethodNone, want: "no account, yt-dlp 2026.08.19"},
		"none, missing":  {runner: ytdlptest.Missing(), method: signin.MethodNone, want: "no account, no yt-dlp"},
		"none, broken":   {runner: broken, method: signin.MethodNone, want: "no account, yt-dlp failed: yt-dlp: broken"},
		"cookies":        {runner: working, method: signin.MethodCookies, browser: "firefox", want: "cookies from Firefox, yt-dlp 2026.08.19"},
		"cookies,broken": {runner: broken, method: signin.MethodCookies, browser: "firefox", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			flow, err := Kind{Ytdlp: tt.runner, Ends: Endpoints{}}.Begin(t.Context(), tt.method,
				cookieInputs(tt.browser, ""), nil, nil, nil)
			require.NoError(t, err)

			found, err := signin.Finish(t.Context(), flow)
			if tt.want == "" {
				require.EqualError(t, err, "read browser cookies: yt-dlp: broken")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, found.Summary)
		})
	}
}

// TestKindPlanEdit covers the Google rule of an edit. Turning on a Google account the source keeps
// a sign-in for reuses it. Turning on one it keeps none for, or a new client, signs in.
//
// An edit that asks to sign in again always signs in. Forgetting the account deletes its fields,
// and any other edit revises the source.
func TestKindPlanEdit(t *testing.T) {
	t.Parallel()

	kept := googleAccount()
	unkept := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{}}
	on := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil}
	client := signin.Inputs{
		Text:    map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn},
		Secrets: map[string]secrets.Secret{signin.FieldClientID: secrets.New("other")},
	}
	forget := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleForget}, Secrets: nil}
	cookies := signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: "firefox"}, Secrets: nil}
	again := signin.Inputs{Text: cookies.Text, Secrets: nil, SignInAgain: true}

	tests := []struct {
		acct *accounts.Account
		in   *signin.Inputs
		want accounts.EditPlan
		name string
	}{
		{&kept, &on, accounts.EditPlan{SignIn: "", Method: signin.MethodNone}, "kept Google on"},
		{&unkept, &on, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "none kept"},
		{&kept, &client, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "new client"},
		{&kept, &again, accounts.EditPlan{SignIn: signin.MethodGoogle, Method: signin.MethodNone}, "again"},
		{
			&kept, &forget,
			accounts.EditPlan{SignIn: "", Method: signin.MethodNone, Forget: youtubelogin.GoogleFields()},
			"forget",
		},
		{&unkept, &forget, accounts.EditPlan{SignIn: "", Method: signin.MethodNone, Forget: []string{}}, "none"},
		{&kept, &cookies, accounts.EditPlan{SignIn: "", Method: signin.MethodNone}, "cookies"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := Kind{}.PlanEdit(tt.acct, tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, plan)
		})
	}
}

// TestKindEditChecks covers what a YouTube edit refuses and how it reports a source. It refuses a
// browser gofi does not read. Its summary says how the source signs in, and a revise can forget the
// Google account's channel.
func TestKindEditChecks(t *testing.T) {
	t.Parallel()

	acct := googleAccount()
	odd := signin.Inputs{Text: map[string]string{youtubelogin.FieldBrowser: "netscape"}, Secrets: nil}

	require.ErrorIs(t, Kind{}.CheckEdit(&acct, &odd), browsers.ErrUnknown)
	require.NoError(t, Kind{}.CheckEdit(&acct, &signin.Inputs{Text: nil, Secrets: nil}))
	assert.Empty(t, Kind{}.MethodOf(&acct))

	summary, err := Kind{}.Summary(&acct)
	require.NoError(t, err)
	assert.Contains(t, summary, "Google account")

	bad := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "odd"}}
	_, err = Kind{}.Summary(&bad)
	require.ErrorContains(t, err, "the YouTube source records a sign-in gofi does not know")

	forget := signin.Inputs{Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleForget}, Secrets: nil}
	forgotten, err := Kind{}.Revise(&acct, &forget)
	require.NoError(t, err)
	assert.Empty(t, forgotten.User)
	assert.Empty(t, forgotten.Extra)
}

// openDB opens a database of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openDB(t *testing.T) *store.Store {
	t.Helper()

	db := storetest.Open(t)

	return db
}

// clientInputs returns the inputs of a Google sign-in with the fake's client.
//
// Returns:
//   - *signin.Inputs: the inputs.
func clientInputs() *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{
		signin.FieldClientID: secrets.New(" " + googletest.ClientID + " "), signin.FieldClientSecret: secrets.New(googletest.ClientSecret),
	}}
}

// prompted takes a Google flow's first step.
//
// Parameters:
//   - t: the test.
//   - flow: the flow.
//
// Returns:
//   - signin.Prompt: the code and the page to enter it on.
func prompted(t *testing.T, flow signin.Flow) signin.Prompt {
	t.Helper()

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)

	return prompt
}

// signInAgain signs the source with key in to the fake's Google account again through the fixture's
// manager, with in.
//
// Parameters:
//   - t: the test.
//   - f: the fixture.
//   - key: the source's key.
//   - in: what the user gave.
//
// Returns:
//   - source.Connection: the source's new connection.
func signInAgain(t *testing.T, f *managerFixture, key string, in *signin.Inputs) source.Connection {
	t.Helper()

	flow, err := f.manager.BeginAgain(t.Context(), key, signin.MethodGoogle, in)
	require.NoError(t, err)

	prompted(t, flow)

	conn, err := f.manager.SignInAgain(t.Context(), key, flow)
	require.NoError(t, err)
	require.NoError(t, conn.Err)

	return conn
}

// TestGoogleAdd covers adding a Google account.
//
// The code shows as Google gives it, with Google's page without its scheme. Once the sign-in is
// approved, the client ID, the client secret, and the refresh token go into the secrets store, one
// item each.
//
// The database keeps the mode and the channel's name. The source lists its library through the API,
// and a second source with a browser's cookies beside the Google account takes the next free name.
func TestGoogleAdd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newManagerFixture(t, &googletest.Options{Channel: "nick", Pending: 1, Playlists: 1})
		ctx := t.Context()

		flow, err := f.manager.Begin(ctx, accounts.KindYouTube, signin.MethodGoogle, clientInputs())
		require.NoError(t, err)

		prompt := prompted(t, flow)
		assert.Equal(t, googletest.UserCode, prompt.Code)
		assert.Equal(t, "www.google.com/device", prompt.URL)
		assert.InDelta(t, 30*time.Minute, prompt.Expires, float64(time.Minute))

		conn, found, err := f.manager.Add(ctx, accounts.KindYouTube, "", flow)
		require.NoError(t, err)
		require.NoError(t, conn.Err)
		assert.Equal(t, name, conn.Name)
		assert.Equal(t, "nick", found.User)
		assert.True(t, holds(t, f.registry, conn.Key))

		added, err := f.manager.ByKey(ctx, conn.Key)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"mode": "google"}, added.Extra)
		assert.ElementsMatch(t, youtubelogin.GoogleFields(), added.Fields)

		for field, want := range map[string]string{
			signin.FieldClientID: googletest.ClientID, signin.FieldClientSecret: googletest.ClientSecret,
			signin.FieldRefreshToken: googletest.RefreshToken,
		} {
			stored, getErr := f.creds.Get(ctx, secrets.Item(added.ID, field))
			require.NoError(t, getErr)
			assert.Equal(t, want, stored.Reveal(), field)
		}

		assert.Len(t, f.creds.Items(), 3, "no access token is stored")

		_, err = flow.Next(ctx)
		require.ErrorIs(t, err, signin.ErrFlowDone)

		page, err := conn.Lists.Playlists(ctx, sourcesQuery())
		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)

		in := clientInputs()
		in.Text[youtubelogin.FieldBrowser] = "brave"

		flow, err = f.manager.Begin(ctx, accounts.KindYouTube, signin.MethodGoogle, in)
		require.NoError(t, err)

		prompted(t, flow)

		both, _, err := f.manager.Add(ctx, accounts.KindYouTube, "", flow)
		require.NoError(t, err)
		assert.Equal(t, "YouTube-2", both.Name)
		assert.Equal(t, "cookies from Brave · Google account · nick", f.summaryOf(t, both.Key))
	})
}

// TestGoogleSignInAgain covers signing in again.
//
// With no client given, the sign-in uses the client the source keeps. The source keeps its ID, key,
// and cookies, but its refresh token and channel name change, and its source is built anew. A
// sign-in again that names cookies records those, and one that drops them records none. An account
// without a client cannot sign in again with none given.
func TestGoogleSignInAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
		ctx := t.Context()
		key := f.add(t, signin.MethodCookies, cookieInputs("brave", "Work")).Key

		first := signInAgain(t, f, key, clientInputs())
		assert.Equal(t, "cookies from Brave (Work) · Google account · nick", f.summaryOf(t, key))

		acct, err := f.manager.ByKey(ctx, key)
		require.NoError(t, err)
		require.NoError(t, f.creds.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, signin.FieldRefreshToken): secrets.New("1//revoked")}))

		f.api.Change(func(opts *googletest.Options) { opts.Channel = "nick's music" })

		again := signInAgain(t, f, key, &signin.Inputs{Text: nil, Secrets: nil})
		assert.Equal(t, key, again.Key)
		assert.NotSame(t, first.Browser, again.Browser, "the source is built anew")
		assert.Equal(t, "cookies from Brave (Work) · Google account · nick's music", f.summaryOf(t, key))

		refresh, err := f.creds.Get(ctx, secrets.Item(acct.ID, signin.FieldRefreshToken))
		require.NoError(t, err)
		assert.Equal(t, googletest.RefreshToken, refresh.Reveal())

		signInAgain(t, f, key, cookieInputs("zen", ""))
		assert.Equal(t, "cookies from Zen · Google account · nick's music", f.summaryOf(t, key))

		signInAgain(t, f, key, cookieInputs("", ""))
		assert.Equal(t, "Google account · nick's music", f.summaryOf(t, key))
		assert.Len(t, f.creds.Items(), 3)

		id, err := f.manager.Kept(ctx, key, signin.FieldClientID)
		require.NoError(t, err)
		assert.Equal(t, googletest.ClientID, id.Reveal())

		cookies := f.add(t, signin.MethodCookies, cookieInputs("firefox", "")).Key

		_, err = f.manager.BeginAgain(ctx, cookies, signin.MethodGoogle, &signin.Inputs{Text: nil, Secrets: nil})
		require.ErrorIs(t, err, secrets.ErrNotFound, "an account without a client cannot sign in again")
	})
}

// TestGoogleEditBoth covers a source with cookies and a Google account beside them.
//
// It is edited with a new sign-in and a new name. Then its Google account is unchecked, which keeps
// its credentials, and checked again, which needs no sign-in. Removing the source deletes every
// credential.
func TestGoogleEditBoth(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
		ctx := t.Context()
		both := "cookies from Brave · Google account · nick"
		key := f.add(t, signin.MethodCookies, cookieInputs("brave", "")).Key

		flow, err := f.manager.BeginAgain(ctx, key, signin.MethodGoogle, clientInputs())
		require.NoError(t, err)

		prompted(t, flow)

		edited, err := f.manager.EditSignIn(ctx, key, "Both", flow)
		require.NoError(t, err)
		assert.Equal(t, "Both", edited.Name)
		assert.Equal(t, both, f.summaryOf(t, key))
		assert.Len(t, f.creds.Items(), 3)

		_, err = f.manager.Edit(ctx, key, "Both", "", &signin.Inputs{
			Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOff}, Secrets: nil,
		})
		require.NoError(t, err)
		assert.Equal(t, "cookies from Brave", f.summaryOf(t, key))
		assert.Len(t, f.creds.Items(), 3, "unchecking the Google account keeps its credentials")

		_, err = f.manager.Edit(ctx, key, "Both", "", &signin.Inputs{
			Text: map[string]string{youtubelogin.FieldGoogle: youtubelogin.GoogleOn}, Secrets: nil,
		})
		require.NoError(t, err, "checking it again needs no sign-in")
		assert.Equal(t, both, f.summaryOf(t, key))

		acct, err := f.manager.ByKey(ctx, key)
		require.NoError(t, err)
		require.NoError(t, accounts.Remove(ctx, f.db, f.creds, &acct))
		assert.Empty(t, f.creds.Items(), "removing the source deletes everything")

		_, err = f.manager.Kept(ctx, key, signin.FieldClientID)
		require.ErrorIs(t, err, accounts.ErrNoAccount)
	})
}

// TestGoogleNoStore covers the Google sign-ins failing before they call Google when the secrets
// store cannot be opened, while a source with no account still adds.
func TestGoogleNoStore(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	ctx := t.Context()
	key := f.add(t, signin.MethodNone, cookieInputs("", "")).Key
	f.manager = f.with(secrets.NewHolder(nil, func(context.Context) (secrets.Store, error) {
		return nil, secrets.ErrUnavailable
	}, nil), ytdlptest.New(t, workingRules(t)...).Runner())

	_, err := f.manager.Begin(ctx, accounts.KindYouTube, signin.MethodGoogle, clientInputs())
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	_, err = f.manager.BeginAgain(ctx, key, signin.MethodGoogle, clientInputs())
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Empty(t, f.api.Calls())

	f.add(t, signin.MethodCookies, cookieInputs("firefox", ""))
}

// TestGoogleLinkFails covers a sign-in that cannot start or finish. The causes are an empty client
// ID or secret, a client of the Desktop type, and a code the user lets expire.
func TestGoogleLinkFails(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		api := googletest.New(t, &googletest.Options{Channel: "nick"})

		_, err := google.Start(t.Context(), api.Client(), "", secrets.New(" "), secrets.New("x"))
		require.EqualError(t, err, "a client ID and a client secret are needed")

		_, err = google.Start(t.Context(), api.Client(), "", secrets.New("x"), secrets.Secret{})
		require.EqualError(t, err, "a client ID and a client secret are needed")

		desktop := googletest.New(t, &googletest.Options{Desktop: true})

		_, err = google.Start(t.Context(), desktop.Client(), "", secrets.New(googletest.ClientID),
			secrets.New(googletest.ClientSecret))
		require.ErrorIs(t, err, signin.ErrInvalidClient)
		require.EqualError(t, err, "start the Google sign-in: the OAuth client was refused: check the client ID and secret, and that the client's type is TVs and Limited Input devices")

		expiring := googletest.New(t, &googletest.Options{Expire: true})

		link, err := google.Start(t.Context(), expiring.Client(), "", secrets.New(googletest.ClientID),
			secrets.New(googletest.ClientSecret))
		require.NoError(t, err)

		err = link.Wait(t.Context())
		require.ErrorIs(t, err, signin.ErrCodeExpired)
		require.ErrorContains(t, err, "the Google code expired")
	})
}

// sourcesQuery returns the first page of a listing.
//
// Returns:
//   - catalog.PlaylistQuery: the page.
func sourcesQuery() catalog.PlaylistQuery {
	return catalog.PlaylistQuery{Offset: 0, Limit: 50, Sort: catalog.PlaylistSourceOrder}
}

// TestNoSecretLeaks covers the failures of a Google account, from the sign-in to the library.
//
// Errors never contain the client secret, a token, the device code, or a query string. The log line
// gofi's logger writes for one does not either. No run of yt-dlp is given one either.
func TestNoSecretLeaks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		yt := ytdlptest.New(t, workingRules(t)...)

		var failures []error

		for _, opts := range []googletest.Options{
			{Desktop: true}, {Deny: true}, {Expire: true}, {Revoked: true}, {Disabled: true}, {Quota: true},
		} {
			api := googletest.New(t, &opts)

			link, err := google.Start(ctx, api.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
			if err != nil {
				failures = append(failures, err)

				continue
			}

			err = link.Wait(ctx)
			if err != nil {
				failures = append(failures, err)
			}

			src := newGoogleSource(t, yt, api)

			_, err = src.Playlists(ctx, sourcesQuery())
			if err != nil {
				failures = append(failures, err)
			}

			_, err = src.PlaylistTracks(ctx, links.LikedVideos)
			if err != nil {
				failures = append(failures, err)
			}

			_, err = src.verify(ctx)
			if err != nil {
				failures = append(failures, err)
			}
		}

		require.Len(t, failures, 14, "the start, the waits, and the library of the three that sign in")

		var logged bytes.Buffer

		log := zerolog.New(&logged)

		for _, err := range failures {
			log.Warn().Err(err).Msg("YouTube failed")

			for _, text := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err), logged.String()} {
				for _, secret := range append(googletest.Credentials(), "?") {
					assert.NotContains(t, text, secret)
				}
			}
		}

		for _, run := range yt.Runs(t) {
			assert.NotContains(t, fmt.Sprint(run), googletest.ClientSecret)
		}
	})
}

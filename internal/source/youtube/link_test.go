// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// openDB opens a database of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openDB(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// clientInputs returns the inputs of a Google sign-in with the fake's client.
//
// Returns:
//   - *signin.Inputs: the inputs.
func clientInputs() *signin.Inputs {
	return &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{
		youtubekind.FieldClientID: secrets.New(" " + googletest.ClientID + " "), youtubekind.FieldClientSecret: secrets.New(googletest.ClientSecret),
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

// signInAgain signs the source with key in to the fake's Google account again through the
// fixture's manager, with in.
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

	flow, err := f.manager.BeginAgain(t.Context(), key, youtubekind.MethodGoogle, in)
	require.NoError(t, err)

	prompted(t, flow)

	conn, err := f.manager.SignInAgain(t.Context(), key, flow)
	require.NoError(t, err)
	require.NoError(t, conn.Err)

	return conn
}

// TestGoogleAdd covers adding a Google account. The code shows as Google gives it, with Google's
// page without its scheme. Once the sign-in is approved, the client ID, the client secret and
// the refresh token reach the secrets store, one item each. The database keeps the mode and the
// channel's name. The source lists its library through the API, and a second source with a
// browser's cookies beside the Google account takes the next free name.
func TestGoogleAdd(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick", Pending: 1, Playlists: 1})
	ctx := t.Context()

	flow, err := f.manager.Begin(ctx, accounts.KindYouTube, youtubekind.MethodGoogle, clientInputs())
	require.NoError(t, err)

	prompt := prompted(t, flow)
	assert.Equal(t, googletest.UserCode, prompt.Code)
	assert.Equal(t, "www.google.com/device", prompt.URL)
	assert.InDelta(t, 30*time.Minute, prompt.Expires, float64(time.Minute))

	conn, found, err := f.manager.Add(ctx, accounts.KindYouTube, flow)
	require.NoError(t, err)
	require.NoError(t, conn.Err)
	assert.Equal(t, youtubekind.Name, conn.Name)
	assert.Equal(t, "nick", found.User)
	assert.True(t, holds(t, f.registry, conn.Key))

	added, err := f.manager.ByKey(ctx, conn.Key)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "google"}, added.Extra)
	assert.ElementsMatch(t, youtubekind.GoogleFields(), added.Fields)

	for field, want := range map[string]string{
		youtubekind.FieldClientID: googletest.ClientID, youtubekind.FieldClientSecret: googletest.ClientSecret,
		youtubekind.FieldRefreshToken: googletest.RefreshToken,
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
	in.Text[youtubekind.FieldBrowser] = "brave"

	flow, err = f.manager.Begin(ctx, accounts.KindYouTube, youtubekind.MethodGoogle, in)
	require.NoError(t, err)

	prompted(t, flow)

	both, _, err := f.manager.Add(ctx, accounts.KindYouTube, flow)
	require.NoError(t, err)
	assert.Equal(t, "YouTube-2", both.Name)
	assert.Equal(t, "cookies from Brave · Google account · nick", f.summaryOf(t, both.Key))
}

// TestGoogleSignInAgain covers signing in again. With no client given, the sign-in uses the
// client the source keeps. The source keeps its ID, key and cookies. Its refresh token and
// channel name change, and its source is built anew. A sign-in again that names cookies records
// those, and one that drops them records none. An account without a client cannot sign in again
// with none given.
func TestGoogleSignInAgain(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()
	key := f.add(t, youtubekind.MethodCookies, cookieInputs("brave", "Work")).Key

	first := signInAgain(t, f, key, clientInputs())
	assert.Equal(t, "cookies from Brave (Work) · Google account · nick", f.summaryOf(t, key))

	acct, err := f.manager.ByKey(ctx, key)
	require.NoError(t, err)
	require.NoError(t, f.creds.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, youtubekind.FieldRefreshToken): secrets.New("1//revoked")}))

	f.api.Change(func(opts *googletest.Options) { opts.Channel = "nick's music" })

	again := signInAgain(t, f, key, &signin.Inputs{Text: nil, Secrets: nil})
	assert.Equal(t, key, again.Key)
	assert.NotSame(t, first.Browser, again.Browser, "the source is built anew")
	assert.Equal(t, "cookies from Brave (Work) · Google account · nick's music", f.summaryOf(t, key))

	refresh, err := f.creds.Get(ctx, secrets.Item(acct.ID, youtubekind.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, googletest.RefreshToken, refresh.Reveal())

	signInAgain(t, f, key, cookieInputs("zen", ""))
	assert.Equal(t, "cookies from Zen · Google account · nick's music", f.summaryOf(t, key))

	signInAgain(t, f, key, cookieInputs("", ""))
	assert.Equal(t, "Google account · nick's music", f.summaryOf(t, key))
	assert.Len(t, f.creds.Items(), 3)

	id, err := f.manager.Kept(ctx, key, youtubekind.FieldClientID)
	require.NoError(t, err)
	assert.Equal(t, googletest.ClientID, id.Reveal())

	cookies := f.add(t, youtubekind.MethodCookies, cookieInputs("firefox", "")).Key

	flow, err := f.manager.BeginAgain(ctx, cookies, youtubekind.MethodGoogle, &signin.Inputs{Text: nil, Secrets: nil})
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.ErrorIs(t, err, secrets.ErrNotFound, "an account without a client cannot sign in again")
}

// TestGoogleEditBoth covers a source with cookies and a Google account beside them. It is edited
// with a new sign-in and a new name. Then its Google account is unchecked, which keeps its
// credentials, and checked again, which needs no sign-in. Removing the source deletes every
// credential.
func TestGoogleEditBoth(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{Channel: "nick"})
	ctx := t.Context()
	both := "cookies from Brave · Google account · nick"
	key := f.add(t, youtubekind.MethodCookies, cookieInputs("brave", "")).Key

	flow, err := f.manager.BeginAgain(ctx, key, youtubekind.MethodGoogle, clientInputs())
	require.NoError(t, err)

	prompted(t, flow)

	edited, err := f.manager.EditSignIn(ctx, key, "Both", flow)
	require.NoError(t, err)
	assert.Equal(t, "Both", edited.Name)
	assert.Equal(t, both, f.summaryOf(t, key))
	assert.Len(t, f.creds.Items(), 3)

	_, err = f.manager.Edit(ctx, key, "Both", "", &signin.Inputs{
		Text: map[string]string{youtubekind.FieldGoogle: youtubekind.GoogleOff}, Secrets: nil,
	})
	require.NoError(t, err)
	assert.Equal(t, "cookies from Brave", f.summaryOf(t, key))
	assert.Len(t, f.creds.Items(), 3, "unchecking the Google account keeps its credentials")

	_, err = f.manager.Edit(ctx, key, "Both", "", &signin.Inputs{
		Text: map[string]string{youtubekind.FieldGoogle: youtubekind.GoogleOn}, Secrets: nil,
	})
	require.NoError(t, err, "checking it again needs no sign-in")
	assert.Equal(t, both, f.summaryOf(t, key))

	acct, err := f.manager.ByKey(ctx, key)
	require.NoError(t, err)
	require.NoError(t, accounts.Remove(ctx, f.db, f.creds, &acct))
	assert.Empty(t, f.creds.Items(), "removing the source deletes everything")

	_, err = f.manager.Kept(ctx, key, youtubekind.FieldClientID)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestGoogleNoStore covers the Google sign-ins failing before they call Google when the secrets
// store cannot be opened, while a source with no account still adds.
func TestGoogleNoStore(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t, &googletest.Options{})
	ctx := t.Context()
	key := f.add(t, youtubekind.MethodNone, cookieInputs("", "")).Key
	f.manager = f.with(secrets.NewHolder(nil, func(context.Context) (secrets.Store, error) {
		return nil, secrets.ErrUnavailable
	}, nil), anyYtdlp)

	_, err := f.manager.Begin(ctx, accounts.KindYouTube, youtubekind.MethodGoogle, clientInputs())
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	_, err = f.manager.BeginAgain(ctx, key, youtubekind.MethodGoogle, clientInputs())
	require.ErrorIs(t, err, secrets.ErrUnavailable)
	assert.Empty(t, f.api.Calls())

	f.add(t, youtubekind.MethodCookies, cookieInputs("firefox", ""))
}

// TestGoogleLinkFails covers a sign-in that cannot start or finish: an empty client ID or
// secret, a client of the Desktop type, and a code the user lets expire.
func TestGoogleLinkFails(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick"})

	_, err := startGoogle(t.Context(), api.Client(), "", secrets.New(" "), secrets.New("x"))
	require.ErrorIs(t, err, ErrNoClient)

	_, err = startGoogle(t.Context(), api.Client(), "", secrets.New("x"), secrets.Secret{})
	require.ErrorIs(t, err, ErrNoClient)

	desktop := googletest.New(t, &googletest.Options{Desktop: true})

	_, err = startGoogle(t.Context(), desktop.Client(), "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, youtubekind.ErrInvalidClient)

	expiring := googletest.New(t, &googletest.Options{Expire: true})

	link, err := startGoogle(t.Context(), expiring.Client(), "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	err = link.Wait(t.Context(), time.Millisecond)
	require.ErrorIs(t, err, youtubekind.ErrCodeExpired)
}

// sourcesQuery returns the first page of a listing.
//
// Returns:
//   - media.ListQuery: the page.
func sourcesQuery() media.ListQuery {
	return media.ListQuery{Offset: 0, Limit: 50}
}

// TestNoSecretLeaks covers every failure of a Google account, from the sign-in to the library.
// No error, nor the log line gofi's logger writes for it, holds the client secret, a token, the
// device code or a query string. No run of yt-dlp is given one either.
func TestNoSecretLeaks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	var failures []error

	for _, opts := range []googletest.Options{
		{Desktop: true}, {Deny: true}, {Expire: true}, {Revoked: true}, {Disabled: true}, {Quota: true},
	} {
		api := googletest.New(t, &opts)

		link, err := startGoogle(ctx, api.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
		if err != nil {
			failures = append(failures, err)

			continue
		}

		err = link.Wait(ctx, time.Millisecond)
		if err != nil {
			failures = append(failures, err)
		}

		src := newGoogleSource(t, yt, api)

		_, err = src.Playlists(ctx, sourcesQuery())
		if err != nil {
			failures = append(failures, err)
		}

		_, err = src.PlaylistTracks(ctx, LikedVideos)
		if err != nil {
			failures = append(failures, err)
		}

		_, err = src.Describe(ctx)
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
			for _, secret := range []string{
				googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix, googletest.DeviceCode,
				"?",
			} {
				assert.NotContains(t, text, secret)
			}
		}
	}

	for _, run := range yt.Runs(t) {
		assert.NotContains(t, fmt.Sprint(run), googletest.ClientSecret)
	}
}

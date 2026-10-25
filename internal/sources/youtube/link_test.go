// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp/ytdlptest"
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

// startTestLink starts a sign-in with the fake's client.
//
// Parameters:
//   - t: the test.
//   - api: the fake Google.
//
// Returns:
//   - *GoogleLink: the sign-in.
func startTestLink(t *testing.T, api *googletest.Fake) *GoogleLink {
	t.Helper()

	link, err := StartGoogle(t.Context(), api.Client(), "", secrets.New(" "+googletest.ClientID+" "),
		secrets.New(googletest.ClientSecret))
	require.NoError(t, err)

	return link
}

// TestGoogleLinkAdd covers adding a Google account: the code shows as Google gives it, with
// Google's page without its scheme, and once approved, the client ID, the client secret and the
// refresh token reach the secrets store, one item each, while the database keeps the mode and
// the channel's name. The source reads its library from the store's credentials.
func TestGoogleLinkAdd(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1, Playlists: 1})
	db, creds := openDB(t), secretstest.NewMemory()
	ctx := t.Context()

	link := startTestLink(t, api)
	assert.Equal(t, googletest.UserCode, link.Code())
	assert.Equal(t, "www.google.com/device", link.Page())
	assert.WithinDuration(t, time.Now().Add(30*time.Minute), link.Expires(), time.Minute)

	_, err := link.Add(ctx, db, creds, "yt", nil)
	require.ErrorIs(t, err, ErrNotApproved)

	require.NoError(t, link.Wait(ctx, time.Millisecond))
	assert.Equal(t, "nick", link.Channel())

	added, err := link.Add(ctx, db, creds, "yt", nil)
	require.NoError(t, err)
	assert.Equal(t, "nick", added.User)
	assert.Equal(t, map[string]string{"mode": "google"}, added.Extra)
	assert.ElementsMatch(t, googleFields, added.Fields)

	for field, want := range map[string]string{
		FieldClientID: googletest.ClientID, FieldClientSecret: googletest.ClientSecret,
		FieldRefreshToken: googletest.RefreshToken,
	} {
		stored, getErr := creds.Get(ctx, secrets.Item(added.ID, field))
		require.NoError(t, getErr)
		assert.Equal(t, want, stored.Reveal(), field)
	}

	assert.Len(t, creds.Items(), 3, "no access token is stored")

	_, err = link.Add(ctx, db, creds, "again", nil)
	require.ErrorIs(t, err, ErrNotApproved, "the link forgets the refresh token")

	found, err := accounts.Find(ctx, db, "yt")
	require.NoError(t, err)

	src, err := Connect(ctx, creds, &found, ytdlptest.New(t).Runner(), api.Client(), Endpoints{})
	require.NoError(t, err)

	login := src.Login()
	assert.Equal(t, "Google account · nick", login.Summary())

	_, err = src.Playlists(ctx, sourcesQuery())
	require.NoError(t, err)
}

// TestGoogleLinkAgain covers signing in again: the new sign-in uses the client the account
// keeps, and the account keeps its ID while its refresh token and channel name change.
func TestGoogleLinkAgain(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	db, creds := openDB(t), secretstest.NewMemory()
	ctx := t.Context()

	link := startTestLink(t, api)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	added, err := link.Add(ctx, db, creds, "yt", nil)
	require.NoError(t, err)
	require.NoError(t, creds.Set(ctx, secrets.Item(added.ID, FieldRefreshToken), secrets.New("1//revoked")))

	api.Change(func(opts *googletest.Options) { opts.Channel = "nick's music" })

	again, err := StartGoogleAgain(ctx, api.Client(), "", creds, &added)
	require.NoError(t, err)

	_, err = again.Relink(ctx, db, creds, &added)
	require.ErrorIs(t, err, ErrNotApproved)

	require.NoError(t, again.Wait(ctx, time.Millisecond))

	relinked, err := again.Relink(ctx, db, creds, &added)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, "nick's music", relinked.User)

	refresh, err := creds.Get(ctx, secrets.Item(added.ID, FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, googletest.RefreshToken, refresh.Reveal())

	cookies := cookieAccount()
	cookies.ID = 99

	_, err = StartGoogleAgain(ctx, api.Client(), "", creds, &cookies)
	require.ErrorIs(t, err, secrets.ErrNotFound, "an account without a client cannot sign in again")
}

// TestGoogleLinkWithCookies covers a Google account beside browser cookies: an add records
// both, a sign-in again from the source's card keeps the cookies, and a sign-in that names the
// cookies to read records those, or none.
func TestGoogleLinkWithCookies(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	db, creds := openDB(t), secretstest.NewMemory()
	ctx := t.Context()

	link := startTestLink(t, api)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	added, err := link.Add(ctx, db, creds, "yt", &browsers.Cookies{Browser: "brave", Profile: "Work"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Work"}, added.Extra)
	assertLogin(t, &added, "cookies from Brave (Work) · Google account · nick")

	again := startTestLink(t, api)
	require.NoError(t, again.Wait(ctx, time.Millisecond))

	kept, err := again.Relink(ctx, db, creds, &added)
	require.NoError(t, err)
	assertLogin(t, &kept, "cookies from Brave (Work) · Google account · nick")

	again = startTestLink(t, api)
	require.NoError(t, again.Wait(ctx, time.Millisecond))

	zen, err := again.RelinkWith(ctx, db, creds, &kept, &browsers.Cookies{Browser: "zen", Profile: ""})
	require.NoError(t, err)
	assertLogin(t, &zen, "cookies from Zen · Google account · nick")

	again = startTestLink(t, api)
	require.NoError(t, again.Wait(ctx, time.Millisecond))

	google, err := again.RelinkWith(ctx, db, creds, &zen, nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "google"}, google.Extra)
	assert.Len(t, creds.Items(), 3)
	assert.Equal(t, added.ID, google.ID)
}

// TestGoogleLinkFails covers a sign-in that cannot start or finish: an empty client ID or
// secret, a client of the Desktop type, and a code the user lets expire.
func TestGoogleLinkFails(t *testing.T) {
	t.Parallel()

	api := googletest.New(t, &googletest.Options{Channel: "nick"})

	_, err := StartGoogle(t.Context(), api.Client(), "", secrets.New(" "), secrets.New("x"))
	require.ErrorIs(t, err, ErrNoClient)

	_, err = StartGoogle(t.Context(), api.Client(), "", secrets.New("x"), secrets.Secret{})
	require.ErrorIs(t, err, ErrNoClient)

	desktop := googletest.New(t, &googletest.Options{Desktop: true})

	_, err = StartGoogle(t.Context(), desktop.Client(), "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	require.ErrorIs(t, err, google.ErrInvalidClient)

	expiring := googletest.New(t, &googletest.Options{Expire: true})

	err = startTestLink(t, expiring).Wait(t.Context(), time.Millisecond)
	require.ErrorIs(t, err, google.ErrCodeExpired)
}

// TestAddWithoutSecrets covers adding a source with no account and one that reads cookies: the
// database keeps the mode, the browser and the profile, and the secrets store is never opened.
func TestAddWithoutSecrets(t *testing.T) {
	t.Parallel()

	db := openDB(t)
	ctx := t.Context()

	anonymous, err := AddAnonymous(ctx, db, "yt")
	require.NoError(t, err)
	assert.Empty(t, anonymous.Extra)
	assert.Empty(t, anonymous.Fields)

	cookies, err := browsers.ParseCookies("firefox:work")
	require.NoError(t, err)

	added, err := AddCookies(ctx, db, "yt-cookies", cookies)
	require.NoError(t, err)
	assert.Empty(t, added.Fields)

	found, err := accounts.Find(ctx, db, "yt-cookies")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox", "profile": "work"}, found.Extra)

	login, err := LoginOf(&found)
	require.NoError(t, err)
	assert.Equal(t, &cookies, login.Cookies)

	_, err = AddCookies(ctx, db, "yt", cookies)
	require.ErrorIs(t, err, accounts.ErrExists)
}

// sourcesQuery returns the first page of a listing.
//
// Returns:
//   - sources.ListQuery: the page.
func sourcesQuery() sources.ListQuery {
	return sources.ListQuery{Offset: 0, Limit: 50}
}

// TestNoSecretLeaks covers every failure of a Google account, from the sign-in to the library:
// no error, nor the log line gofi's logger writes for it, holds the client secret, a token, the
// device code or a query string, and no run of yt-dlp is given one.
func TestNoSecretLeaks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--version", Stdout: "2026.08.19\n"})

	var failures []error

	for _, opts := range []googletest.Options{
		{Desktop: true}, {Deny: true}, {Expire: true}, {Revoked: true}, {Disabled: true}, {Quota: true},
	} {
		api := googletest.New(t, &opts)

		link, err := StartGoogle(ctx, api.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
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

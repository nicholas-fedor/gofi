// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// googleOptions returns options that sign in to fake, keep credentials in store, and answer
// the questions with replies.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Google.
//   - store: the secrets store.
//   - replies: the answers, the client ID then the client secret.
//
// Returns:
//   - *Options: the options.
func googleOptions(t *testing.T, fake *googletest.Fake, store *secretstest.Memory, replies ...string) *Options {
	t.Helper()

	return &Options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask:   answers(replies...),
		HTTP:  fake.Client(),
		Ytdlp: func() (Ytdlp, error) { return answering(t, "2026.08.19", nil), nil },
		YouTube: describing(t, "", errors.New("unused"), func(secrets.Store) {
			t.Error("the add builds no source")
		}),
	}
}

// fastGoogle is a Google sign-in that checks for approval every millisecond.
//
// Returns:
//   - *YouTubeLogin: the login.
func fastGoogle() *YouTubeLogin {
	return &YouTubeLogin{Cookies: "", Poll: time.Millisecond, Wait: 0, Google: true}
}

// TestAddYouTubeGoogle covers adding a Google account: the client ID and secret are asked for,
// the device step prints Google's page and the code as Google gives it, with how long it lasts,
// and once approved, the secrets store keeps the client and the refresh token and the result
// names the channel. Nothing printed holds a secret, a token or the device code. The source
// test then reads the credentials without changing them, and a sign-in Google no longer accepts
// names the commands that sign in again.
func TestAddYouTubeGoogle(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 2})
	sess, store, _ := fixture(t)
	opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, AddYouTube(ctx, &out, sess, "", fastGoogle(), opts))
	assert.Regexp(t, `^Go to www\.google\.com/device and enter:\n\n  GQVQ-JKEC\n\n`+
		`Waiting for approval · expires in (30:00|29:59)\n`+
		`Added YouTube \(Google account · nick\), which plays YouTube through yt-dlp 2026\.08\.19\. `+
		`It shows in gofi from its next start\.\n$`, out.String())
	assertNoSecrets(t, out.String())

	acct, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)
	assert.Equal(t, "nick", acct.User)
	assert.ElementsMatch(t, []string{youtube.FieldClientID, youtube.FieldClientSecret, youtube.FieldRefreshToken},
		acct.Fields)
	assert.Len(t, store.Items(), 3)

	out.Reset()

	opts.YouTube = describing(t, "yt-dlp 2026.08.19, Google account · nick, 14 playlists", nil,
		func(creds secrets.Store) {
			refresh, getErr := creds.Get(ctx, secrets.Item(acct.ID, youtube.FieldRefreshToken))
			require.NoError(t, getErr)
			assert.Equal(t, googletest.RefreshToken, refresh.Reveal())
			assert.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, youtube.FieldRefreshToken), secrets.New("x")))
		})
	require.NoError(t, Test(ctx, &out, sess, YouTubeName, opts))
	assert.Equal(t, "YouTube works (yt-dlp 2026.08.19, Google account · nick, 14 playlists).\n", out.String())

	kept, err := store.Get(ctx, secrets.Item(acct.ID, youtube.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, googletest.RefreshToken, kept.Reveal(), "the test changes no credential")

	signedOut := fmt.Errorf("%w: %w", sources.ErrSignIn, google.ErrSignedOut)
	opts.YouTube = describing(t, "", signedOut, func(secrets.Store) {})

	err = Test(ctx, &out, sess, YouTubeName, opts)
	require.ErrorIs(t, err, sources.ErrSignIn)
	assert.Contains(t, err.Error(), "sign in again on its card in gofi's Sources view, or run gofi source edit "+
		"YouTube --google")

	require.ErrorIs(t, AddYouTube(ctx, &out, sess, "", fastGoogle(), googleOptions(t, fake, store)),
		accounts.ErrExists, "a name in use is refused before anything is asked")
}

// TestAddYouTubeBoth covers adding a source with a browser's cookies and a Google account
// together: the account records both, the browser and profile as details and the client and
// refresh token in the secrets store, and the result names both.
func TestAddYouTubeBoth(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
	sess, store, _ := fixture(t)
	opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
	ctx := t.Context()
	login := fastGoogle()
	login.Cookies = "brave:Profile 1"

	var out bytes.Buffer

	require.NoError(t, AddYouTube(ctx, &out, sess, "", login, opts))
	assert.Contains(t, out.String(), "Added YouTube (cookies from Brave (Profile 1) · Google account · nick), "+
		"which plays YouTube through yt-dlp 2026.08.19.")
	assertNoSecrets(t, out.String())

	acct, err := accounts.Find(ctx, sess.Store, YouTubeName)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Profile 1"},
		acct.Extra)
	assert.Equal(t, "nick", acct.User)
	assert.Len(t, store.Items(), 3)
}

// TestAddYouTubeGoogleFails covers a Google sign-in that cannot finish: a client of the Desktop
// type, which the message names the right type for, a refusal, a code that expires, a wait that
// runs out, an empty client ID, and a secrets store that cannot be opened, which is checked
// before anything is asked. None leaves a source or a credential behind, and none prints a
// secret.
func TestAddYouTubeGoogleFails(t *testing.T) {
	t.Parallel()

	// cases lists each fake, the answers and the timing, and the error the add gives.
	cases := []struct {
		name    string
		opts    googletest.Options
		replies []string
		wait    time.Duration
		down    bool
		want    error
	}{
		{name: "desktop client", opts: googletest.Options{Desktop: true}, want: google.ErrInvalidClient},
		{name: "denied", opts: googletest.Options{Deny: true}, want: google.ErrDenied},
		{name: "expired", opts: googletest.Options{Expire: true}, want: ErrNotApproved},
		{name: "wait ran out", opts: googletest.Options{Pending: 100000}, wait: 30 * time.Millisecond, want: ErrNotApproved},
		{name: "no client ID", replies: []string{" ", googletest.ClientSecret}, want: youtube.ErrNoClient},
		{name: "no answer", replies: []string{googletest.ClientID}, want: errNoAnswer},
		{name: "store down", down: true, want: secrets.ErrUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fake := googletest.New(t, &tc.opts)
			sess, store, _ := fixture(t)
			store.SetDown(tc.down)

			replies := tc.replies
			if replies == nil {
				replies = []string{googletest.ClientID, googletest.ClientSecret}
			}

			login := fastGoogle()
			login.Wait = tc.wait

			var out bytes.Buffer

			err := AddYouTube(t.Context(), &out, sess, "", login, googleOptions(t, fake, store, replies...))
			require.ErrorIs(t, err, tc.want)
			assertNoSecrets(t, out.String()+err.Error())

			if errors.Is(tc.want, google.ErrInvalidClient) {
				assert.Contains(t, err.Error(), "TVs and Limited Input devices")
			}

			store.SetDown(false)
			assert.Empty(t, store.Items())

			all, listErr := accounts.List(t.Context(), sess.Store)
			require.NoError(t, listErr)
			assert.Empty(t, all)
		})
	}
}

// TestCountdown covers how long a code lasts as the device step writes it.
func TestCountdown(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "30:00", countdown(30*time.Minute))
	assert.Equal(t, "4:05", countdown(4*time.Minute+5*time.Second))
	assert.Equal(t, "0:00", countdown(-time.Second))
}

// assertNoSecrets checks that text holds none of the fake's secrets, tokens or codes.
//
// Parameters:
//   - t: the test.
//   - text: what was printed.
func assertNoSecrets(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix, googletest.DeviceCode,
	} {
		assert.NotContains(t, text, secret)
	}
}

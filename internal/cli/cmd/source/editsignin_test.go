// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/signin"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
)

// googleOptions returns options that sign in to fake and keep credentials in store. They answer
// the questions with replies. They find yt-dlp 2026.08.19 as often as they look for it.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Google.
//   - store: the secrets store.
//   - replies: the answers, the client ID then the client secret.
//
// Returns:
//   - *options: the options.
func googleOptions(t *testing.T, fake *googletest.Fake, store *secretstest.Memory, replies ...string) *options {
	t.Helper()

	return &options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask:   answers(replies...),
		HTTP:  fake.Client(),
		Ytdlp: answering("2026.08.19", nil),
		Connector: manager.NewConnector(map[string]accounts.Kind{
			accounts.KindYouTube: describing(youTubeKind(true, time.Millisecond), "", errors.New("unused"),
				func(secrets.Store) { t.Error("the add checks no source") }),
		}),
	}
}

// fastGoogle returns the flags of a Google sign-in, whose test options check for approval every
// millisecond.
//
// Returns:
//   - sourceflags.AddFlags: the flags.
func fastGoogle() sourceflags.AddFlags {
	return sourceflags.AddFlags{Google: true}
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

// TestAddYouTubeGoogle covers adding a Google account. The client ID and secret are asked for.
// The device step prints Google's page and the code as Google gives it, with how long it lasts.
// Once approved, the secrets store keeps the client and the refresh token, and the result names
// the channel. Nothing printed holds a secret, a token or the device code. The source test then
// reads the credentials without changing them. A sign-in Google no longer accepts names the
// commands that sign in again.
func TestAddYouTubeGoogle(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 2})
	sess, store, _ := fixture(t)
	opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", fastGoogle(), opts))
	assert.Regexp(t, `^Go to www\.google\.com/device and enter:\n\n  GQVQ-JKEC\n\n`+
		`Waiting for approval · expires in (30:00|29:59)\n`+
		`Added YouTube \(Google account · nick\), which plays YouTube through yt-dlp 2026\.08\.19\. `+
		`It shows in gofi from its next start\.\n$`, out.String())
	assertNoSecrets(t, out.String())

	acct, err := accounts.Find(ctx, sess.Store, youTubeName)
	require.NoError(t, err)
	assert.Equal(t, "nick", acct.User)
	assert.ElementsMatch(t, []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken},
		acct.Fields)
	assert.Len(t, store.Items(), 3)

	out.Reset()

	opts.Connector = manager.NewConnector(map[string]accounts.Kind{
		accounts.KindYouTube: describing(youTubeKind(true, 0), "yt-dlp 2026.08.19, Google account · nick, 14 playlists",
			nil, func(creds secrets.Store) {
				refresh, getErr := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldRefreshToken))
				require.NoError(t, getErr)
				assert.Equal(t, googletest.RefreshToken, refresh.Reveal())
				assert.NoError(t, creds.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, signin.FieldRefreshToken): secrets.New("x")}))
			}),
	})
	require.NoError(t, testAccount(ctx, &out, sess, youTubeName, opts))
	assert.Equal(t, "YouTube works (yt-dlp 2026.08.19, Google account · nick, 14 playlists).\n", out.String())

	kept, err := store.Get(ctx, secrets.Item(acct.ID, signin.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, googletest.RefreshToken, kept.Reveal(), "the test changes no credential")

	signedOut := fmt.Errorf("%w: %w", source.ErrSignIn, google.ErrSignedOut)
	opts.Connector = manager.NewConnector(map[string]accounts.Kind{
		accounts.KindYouTube: describing(youTubeKind(true, 0), "", signedOut, func(secrets.Store) {}),
	})

	err = testAccount(ctx, &out, sess, youTubeName, opts)
	require.ErrorIs(t, err, source.ErrSignIn)
	assert.Contains(t, err.Error(), "sign in again on its card in gofi's Sources view, or run gofi source edit "+
		"YouTube --google")

	require.ErrorIs(t, addYouTube(ctx, &out, sess, "", fastGoogle(), googleOptions(t, fake, store)),
		accounts.ErrExists, "a name in use is refused before anything is asked")
}

// TestAddYouTubeBoth covers adding a source with a browser's cookies and a Google account
// together. The account records the browser and profile as details. It keeps the client and
// refresh token in the secrets store. The result names both.
func TestAddYouTubeBoth(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
	sess, store, _ := fixture(t)
	opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
	ctx := t.Context()
	login := fastGoogle()
	login.Cookies = "brave:Profile 1"

	var out bytes.Buffer

	require.NoError(t, addYouTube(ctx, &out, sess, "", login, opts))
	assert.Contains(t, out.String(), "Added YouTube (cookies from Brave (Profile 1) · Google account · nick), "+
		"which plays YouTube through yt-dlp 2026.08.19.")
	assertNoSecrets(t, out.String())

	acct, err := accounts.Find(ctx, sess.Store, youTubeName)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Profile 1"},
		acct.Extra)
	assert.Equal(t, "nick", acct.User)
	assert.Len(t, store.Items(), 3)
}

// TestAddYouTubeGoogleFails covers a Google sign-in that cannot finish:
//   - a client of the Desktop type, which the message names the right type for.
//   - a refusal.
//   - a code that expires.
//   - a wait that runs out.
//   - an empty client ID.
//   - a secrets store that cannot be opened, which is checked before anything is asked.
//
// None leaves a source or a credential behind, and none prints a secret.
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
		{name: "desktop client", opts: googletest.Options{Desktop: true}, want: youtubekind.ErrInvalidClient},
		{name: "denied", opts: googletest.Options{Deny: true}, want: youtubekind.ErrDenied},
		{name: "expired", opts: googletest.Options{Expire: true}, want: errNotApproved},
		{name: "wait ran out", opts: googletest.Options{Pending: 100000}, wait: 30 * time.Millisecond, want: errNotApproved},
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

			opts := googleOptions(t, fake, store, replies...)
			opts.Wait = tc.wait

			var out bytes.Buffer

			err := addYouTube(t.Context(), &out, sess, "", fastGoogle(), opts)
			require.ErrorIs(t, err, tc.want)
			assertNoSecrets(t, out.String()+err.Error())

			if errors.Is(tc.want, youtubekind.ErrInvalidClient) {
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

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
)

// googleOptions returns options that sign in to fake and keep credentials in store, answering the
// questions with replies. They find yt-dlp 2026.08.19 as often as they look for it.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Google.
//   - store: the secrets store.
//   - replies: the answers. Those are the client ID and then the client secret.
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
		Kinds: map[string]accounts.Kind{
			accounts.KindYouTube: describing(youTubeKind(true), "", errors.New("unused"),
				func(secrets.Store) { t.Error("the add checks no source") }),
		},
	}
}

// assertNoSecrets checks that text holds none of the fake's secrets, tokens, or codes.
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

// TestAddYouTubeGoogle covers adding a Google account.
//
// The client ID and secret are asked for. The device step prints Google's page and the code as
// Google gives it, with how long it lasts. Once approved, the secrets store keeps the client and
// the refresh token, and the result shows the channel.
//
// The secrets, the tokens, and the device code are not printed. The source test then reads the
// credentials without changing them. A sign-in that Google has stopped accepting fails, and the
// failure gives the commands that sign in again.
func TestAddYouTubeGoogle(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 2})
		sess, store, _ := fixture(t)
		opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
		ctx := t.Context()

		var out bytes.Buffer

		require.NoError(t, addYouTube(ctx, &out, sess, "", sourceflags.AddFlags{Google: true}, opts))
		assert.Regexp(t, `^Go to www\.google\.com/device and enter:\n\n  GQVQ-JKEC\n\n`+
			`Waiting for approval · expires in (30:00|29:59)\n`+
			`Added YouTube \(Google account · nick\), which plays YouTube through yt-dlp 2026\.08\.19\. `+
			`It shows in gofi from its next start\.\n$`, out.String())
		assertNoSecrets(t, out.String())

		acct, err := accounts.Find(ctx, sess.Store, "YouTube")
		require.NoError(t, err)
		assert.Equal(t, "nick", acct.User)
		assert.ElementsMatch(t, []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken},
			acct.Fields)
		assert.Len(t, store.Items(), 3)

		out.Reset()

		opts.Kinds = map[string]accounts.Kind{
			accounts.KindYouTube: describing(youTubeKind(true), "yt-dlp 2026.08.19, Google account · nick, 14 playlists",
				nil, func(creds secrets.Store) {
					refresh, getErr := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldRefreshToken))
					require.NoError(t, getErr)
					assert.Equal(t, googletest.RefreshToken, refresh.Reveal())
					assert.NoError(t, creds.Set(ctx, map[string]secrets.Secret{secrets.Item(acct.ID, signin.FieldRefreshToken): secrets.New("x")}))
				}),
		}
		require.NoError(t, testAccount(ctx, &out, sess, "YouTube", opts))
		assert.Equal(t, "YouTube works (yt-dlp 2026.08.19, Google account · nick, 14 playlists).\n", out.String())

		kept, err := store.Get(ctx, secrets.Item(acct.ID, signin.FieldRefreshToken))
		require.NoError(t, err)
		assert.Equal(t, googletest.RefreshToken, kept.Reveal(), "the test changes no credential")

		signedOut := fmt.Errorf("%w: %w", source.ErrSignIn, google.ErrSignedOut)
		opts.Kinds = map[string]accounts.Kind{
			accounts.KindYouTube: describing(youTubeKind(true), "", signedOut, func(secrets.Store) {}),
		}

		err = testAccount(ctx, &out, sess, "YouTube", opts)
		require.ErrorIs(t, err, source.ErrSignIn)
		assert.Contains(t, err.Error(), "sign in again on its card in gofi's Sources view, or run gofi source edit "+
			"YouTube --sign-in")

		require.ErrorIs(t, addYouTube(ctx, &out, sess, "youtube", sourceflags.AddFlags{Google: true}, googleOptions(t, fake, store)),
			accounts.ErrExists, "a typed name in use is refused before anything is asked")
	})
}

// TestAddYouTubeBoth covers adding a source with a browser's cookies and a Google account together.
// The account records the browser and profile as details, the secrets store keeps the client and
// refresh token, and the result shows both.
func TestAddYouTubeBoth(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := googletest.New(t, &googletest.Options{Channel: "nick", Pending: 1})
		sess, store, _ := fixture(t)
		opts := googleOptions(t, fake, store, googletest.ClientID, googletest.ClientSecret)
		ctx := t.Context()
		login := sourceflags.AddFlags{Google: true}
		login.Cookies = "brave:Profile 1"

		var out bytes.Buffer

		require.NoError(t, addYouTube(ctx, &out, sess, "", login, opts))
		assert.Contains(t, out.String(), "Added YouTube (cookies from Brave (Profile 1) · Google account · nick), "+
			"which plays YouTube through yt-dlp 2026.08.19.")
		assertNoSecrets(t, out.String())

		acct, err := accounts.Find(ctx, sess.Store, "YouTube")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Profile 1"},
			acct.Extra)
		assert.Equal(t, "nick", acct.User)
		assert.Len(t, store.Items(), 3)
	})
}

// TestAddYouTubeGoogleFails covers a Google sign-in that cannot finish:
//   - a client of the Desktop type, whose message gives the right type.
//   - a refusal.
//   - a code that expires.
//   - a wait that runs out.
//   - an empty client ID.
//   - a secrets store that cannot be opened, which is checked before anything is asked.
//
// None leaves a source or a credential behind, and none prints a secret.
func TestAddYouTubeGoogleFails(t *testing.T) {
	t.Parallel()

	// cases lists each fake, the answers, the timing, and the error the add gives.
	cases := []struct {
		name    string
		opts    googletest.Options
		replies []string
		wait    time.Duration
		down    bool
		want    error
		text    string
	}{
		{
			name: "desktop client", opts: googletest.Options{Desktop: true}, want: signin.ErrInvalidClient,
			text: "sign in to Google: start the Google sign-in: the OAuth client was refused: check the client ID " +
				"and secret, and that the client's type is TVs and Limited Input devices",
		},
		{
			name: "denied", opts: googletest.Options{Deny: true}, want: signin.ErrDenied,
			text: "sign in to Google: finish the Google sign-in: the sign-in was refused in the Google account",
		},
		{
			name: "expired", opts: googletest.Options{Expire: true}, want: steps.ErrNotApproved,
			text: "the sign-in was not approved in time, run the command again",
		},
		{
			name: "wait ran out", opts: googletest.Options{Pending: 100000}, wait: 30 * time.Millisecond,
			want: steps.ErrNotApproved, text: "the sign-in was not approved in time, run the command again",
		},
		{
			name: "no client ID", replies: []string{" ", googletest.ClientSecret}, want: nil,
			text: "sign in to Google: a client ID and a client secret are needed",
		},
		{
			name: "no answer", replies: []string{googletest.ClientID}, want: errNoAnswer,
			text: "ask for the client secret: no answer",
		},
		{name: "store down", down: true, want: secrets.ErrUnavailable, text: "secret store unavailable"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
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

				err := addYouTube(t.Context(), &out, sess, "", sourceflags.AddFlags{Google: true}, opts)
				require.EqualError(t, err, tc.text)

				if tc.want != nil {
					require.ErrorIs(t, err, tc.want)
				}

				assertNoSecrets(t, out.String()+err.Error())

				store.SetDown(false)
				assert.Empty(t, store.Items())

				all, listErr := accounts.List(t.Context(), sess.Store)
				require.NoError(t, listErr)
				assert.Empty(t, all)
			})
		})
	}
}

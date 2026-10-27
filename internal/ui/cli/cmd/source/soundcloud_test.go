// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// signInLink finds the sign-in link the command printed.
var signInLink = regexp.MustCompile(`(?m)^  (https://secure\.soundcloud\.com/authorize\?\S+)$`)

// soundCloudUser plays the user of a SoundCloud sign-in on the terminal: it gives the app's
// client ID and secret, and at each address prompt, the answer the next step gives.
type soundCloudUser struct {
	// t is the test.
	t *testing.T
	// fake is the fake SoundCloud.
	fake *soundcloudtest.Fake
	// out is where the command prints the link.
	out *bytes.Buffer
	// steps answer the address prompts in turn.
	steps []func(user *soundCloudUser) string
}

// fastSoundCloud is a sign-in that listens on a free port.
func fastSoundCloud() *soundCloudLogin {
	return &soundCloudLogin{Listen: "127.0.0.1:0", Wait: 0}
}

// asker returns the asker that plays the user.
func (u *soundCloudUser) asker() secrets.Asker {
	return func(label string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) {
			switch label {
			case "Client ID: ":
				return secrets.New(soundcloudtest.ClientID), nil
			case "Client secret: ":
				return secrets.New(soundcloudtest.ClientSecret), nil
			default:
				if len(u.steps) == 0 {
					return secrets.Secret{}, errNoAnswer
				}

				step := u.steps[0]
				u.steps = u.steps[1:]

				return secrets.New(step(u)), nil
			}
		}
	}
}

// approved opens the printed link in the browser and returns the address the browser ends on.
func (u *soundCloudUser) approved() string {
	u.t.Helper()

	all := signInLink.FindAllStringSubmatch(u.out.String(), -1)
	require.NotEmpty(u.t, all, "the link was printed: %s", u.out.String())

	// The last link printed is the sign-in that waits.
	found := all[len(all)-1]

	browser := u.fake.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(u.t.Context(), http.MethodGet, found[1], http.NoBody)
	require.NoError(u.t, err)

	resp, err := browser.Do(req)
	require.NoError(u.t, err)
	require.NoError(u.t, resp.Body.Close())

	return resp.Header.Get("Location")
}

// paste is a step that pastes the address the browser ends on.
func paste(user *soundCloudUser) string {
	return user.approved()
}

// arrive is a step that lets the browser reach the loopback listener, then presses enter.
func arrive(user *soundCloudUser) string {
	req, err := http.NewRequestWithContext(user.t.Context(), http.MethodGet, user.approved(), http.NoBody)
	require.NoError(user.t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(user.t, err)
	require.NoError(user.t, resp.Body.Close())

	return ""
}

// soundCloudOptions returns options that sign in to fake as user, with store.
func soundCloudOptions(fake *soundcloudtest.Fake, store *secretstest.Memory, user *soundCloudUser) *options {
	return &options{
		Secrets: func(ctx context.Context) (secrets.Store, error) {
			err := store.Check(ctx)
			if err != nil {
				return nil, err
			}

			return store, nil
		},
		Ask: user.asker(), HTTP: fake.Client(), Ytdlp: nil, YouTube: nil,
		Connector: accounts.NewConnector(map[string]accounts.Kind{
			accounts.KindSoundCloud: soundcloud.Kind{Listen: soundcloud.ListenAddress, Base: ""},
		}),
	}
}

// assertNoSoundCloudSecrets checks that a text holds none of the fake's secrets.
func assertNoSoundCloudSecrets(t *testing.T, text string) {
	t.Helper()

	for _, secret := range []string{
		soundcloudtest.ClientSecret, soundcloudtest.AccessPrefix, soundcloudtest.RefreshPrefix,
		soundcloudtest.CodePrefix, soundcloudtest.Signature,
	} {
		assert.NotContains(t, text, secret)
	}
}

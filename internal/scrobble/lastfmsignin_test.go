// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// linkPoll is how often the tests' sign-ins ask the fake, short so they wait little.
const linkPoll = 10 * time.Millisecond

// accountInputs returns the inputs of a Last.fm API account.
//
// Parameters:
//   - key: the API key.
//   - secret: the shared secret.
//
// Returns:
//   - *signin.Inputs: the inputs.
func accountInputs(key, secret string) *signin.Inputs {
	return &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		FieldAPIKey: secrets.New(key), FieldSharedSecret: secrets.New(secret),
	}}
}

// TestLastfmSignIn covers a Last.fm sign-in:
//   - the start hands out a token, and the first step shows the page with the API key and the
//     token for an hour.
//   - the next step goes on while the user has not allowed gofi, and ends once the fake allows
//     the token.
//   - the result names the account and holds the API account and the session key by item.
func TestLastfmSignIn(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, fmAccount)
	service := lastfmService{root: fake.URL(), poll: linkPoll}

	flow, err := service.Begin(t.Context(), MethodAPIAccount, accountInputs(fmAccount.Key, fmAccount.Secret),
		http.DefaultClient)
	require.NoError(t, err)

	step, err := flow.Next(t.Context())
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(prompt.URL, lastfm.AuthURL+"?"), prompt.URL)
	assert.Contains(t, prompt.URL, "api_key="+fmAccount.Key)
	assert.Equal(t, time.Hour, prompt.Expires)

	waiting, cancel := context.WithTimeout(t.Context(), 5*linkPoll)
	_, err = flow.Next(waiting)

	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded, "the wait goes on until the user allows gofi")

	go func() {
		time.Sleep(2 * linkPoll)
		fake.Allow()
	}()

	result, err := signin.Finish(t.Context(), flow)
	require.NoError(t, err)
	assert.Equal(t, fmAccount.User, result.User)
	assert.Equal(t, fmAccount.Session, result.Secrets[itemLastfmSession].Reveal())
	assert.Equal(t, fmAccount.Key, result.Secrets[itemLastfmKey].Reveal())
	assert.Equal(t, fmAccount.Secret, result.Secrets[itemLastfmSecret].Reveal())

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, ErrFlowClosed, "a finished flow is closed")
}

// TestLastfmSignInFailures covers the sign-ins that end without a result:
//   - an unknown method.
//   - a refused API account at the start.
//   - an address that is not http.
//   - a refusal while waiting.
//   - a flow closed, which shows no page and waits no more.
func TestLastfmSignInFailures(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, fmAccount)
	service := lastfmService{root: fake.URL(), poll: linkPoll}

	_, err := service.Begin(t.Context(), "password", accountInputs("k", "s"), http.DefaultClient)
	require.ErrorIs(t, err, signin.ErrUnknownMethod)

	_, err = service.Begin(t.Context(), MethodAPIAccount, accountInputs("wrong-key", fmAccount.Secret),
		http.DefaultClient)
	require.ErrorIs(t, err, lastfm.ErrSignIn)

	_, err = lastfmService{root: "ftp://example", poll: linkPoll}.Begin(t.Context(), MethodAPIAccount,
		accountInputs("k", "s"), http.DefaultClient)
	require.ErrorIs(t, err, lastfm.ErrBadURL)

	// refusing hands out a token, then refuses the signature of every session asked for it.
	refusing := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()

		if req.Form.Get("method") == "auth.getToken" {
			_, _ = io.WriteString(resp, `{"token":"token-1"}`)

			return
		}

		_, _ = io.WriteString(resp, `{"error":13,"message":"Invalid method signature supplied"}`)
	}))
	t.Cleanup(refusing.Close)

	flow, err := lastfmService{root: refusing.URL, poll: linkPoll}.Begin(t.Context(), MethodAPIAccount,
		accountInputs("k-refused", "s-refused"), http.DefaultClient)
	require.NoError(t, err)

	_, err = signin.Finish(t.Context(), flow)
	require.ErrorIs(t, err, signin.ErrNeedsUser, "the page comes first")

	flow, err = lastfmService{root: refusing.URL, poll: linkPoll}.Begin(t.Context(), MethodAPIAccount,
		accountInputs("k-refused", "s-refused"), http.DefaultClient)
	require.NoError(t, err)

	_, err = flow.Next(t.Context())
	require.NoError(t, err)

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, lastfm.ErrSignIn, "a refusal ends the wait")
	require.NotErrorIs(t, err, lastfm.ErrNotAllowed)

	require.NoError(t, flow.Close())

	_, err = flow.Next(t.Context())
	require.ErrorIs(t, err, ErrFlowClosed)
}

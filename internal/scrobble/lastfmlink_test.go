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
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// linkPoll is how often the tests' sign-ins ask the fake, short so they wait little.
const linkPoll = 10 * time.Millisecond

// TestLastfmLink covers a Last.fm sign-in as the Settings view runs it:
//   - the start hands out a token.
//   - the page carries the API key and the token.
//   - the wait goes on while the user has not allowed gofi, and ends once the fake allows the
//     token.
//   - keeping the sign-in links Last.fm with the API account and the session key in the secrets
//     store.
func TestLastfmLink(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, fmAccount)
	link, err := StartLastfm(t.Context(), fake.URL(), secrets.New(fmAccount.Key), secrets.New(fmAccount.Secret),
		http.DefaultClient)
	require.NoError(t, err)

	page := link.Page().Reveal()
	assert.True(t, strings.HasPrefix(page, lastfm.AuthURL+"?"), page)
	assert.Contains(t, page, "api_key="+fmAccount.Key)
	assert.Equal(t, secrets.Redacted, link.Page().String(), "the page never shows")

	waiting, cancel := context.WithTimeout(t.Context(), 5*linkPoll)
	_, err = link.Wait(waiting, linkPoll)

	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded, "the wait goes on until the user allows gofi")

	go func() {
		time.Sleep(2 * linkPoll)
		fake.Allow()
	}()

	session, err := link.Wait(t.Context(), linkPoll)
	require.NoError(t, err)
	assert.Equal(t, fmAccount.User, session.User)

	db, creds := openStore(t), secretstest.NewMemory()
	require.NoError(t, link.Keep(t.Context(), db, creds, &session))

	statuses, err := Statuses(t.Context(), db, builtin)
	require.NoError(t, err)
	assert.Equal(t, Status{Setting: settings.Lastfm, Service: Lastfm, User: fmAccount.User, Queued: 0, Linked: true}, statuses[1])

	stored, err := creds.Get(t.Context(), itemLastfmSession)
	require.NoError(t, err)
	assert.Equal(t, fmAccount.Session, stored.Reveal())
}

// TestLastfmLinkFailures covers the sign-ins that end without a link:
//   - a refused API account at the start.
//   - an address that is not http.
//   - a refusal while waiting.
//   - a link forgotten, which shows no page, waits no more and keeps nothing.
func TestLastfmLinkFailures(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, fmAccount)

	_, err := StartLastfm(t.Context(), fake.URL(), secrets.New("wrong-key"), secrets.New(fmAccount.Secret),
		http.DefaultClient)
	require.ErrorIs(t, err, lastfm.ErrSignIn)

	_, err = StartLastfm(t.Context(), "ftp://example", secrets.New("k"), secrets.New("s"), http.DefaultClient)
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

	link, err := StartLastfm(t.Context(), refusing.URL, secrets.New("k-refused"), secrets.New("s-refused"),
		http.DefaultClient)
	require.NoError(t, err)

	_, err = link.Wait(t.Context(), linkPoll)
	require.ErrorIs(t, err, lastfm.ErrSignIn, "a refusal ends the wait")
	require.NotErrorIs(t, err, lastfm.ErrNotAllowed)

	link.Forget()
	assert.True(t, link.Page().Empty())

	_, err = link.Wait(t.Context(), linkPoll)
	require.ErrorIs(t, err, ErrLinkForgotten)
	require.ErrorIs(t, link.Keep(t.Context(), openStore(t), secretstest.NewMemory(), &lastfm.Session{}),
		ErrLinkForgotten)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// startLink starts a sign-in to the fake's app on a free loopback port.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//
// Returns:
//   - *appSignIn: the sign-in, closed when the test ends.
func startLink(t *testing.T, fake *soundcloudtest.Fake) *appSignIn {
	t.Helper()

	link, err := startAt(t.Context(), fake.Client(), "", secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret), "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() { _ = link.Close() })

	return link
}

// browse plays the user's browser, opening the sign-in link on the fake and reading the address the
// approval sends it to, without following it.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in.
//
// Returns:
//   - string: the address the browser ends on.
func browse(t *testing.T, fake *soundcloudtest.Fake, link *appSignIn) string {
	t.Helper()

	browser := fake.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link.pageURL(), http.NoBody)
	require.NoError(t, err)

	resp, err := browser.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	location, err := resp.Location()
	require.NoError(t, err)

	return location.String()
}

// TestLinkWait covers a browser on the same machine, whose redirect the loopback listener receives.
// The wait trades the code and reads the username, and a paste after it changes nothing.
func TestLinkWait(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	link := startLink(t, fake)

	require.NoError(t, link.listening())
	assert.Equal(t, link.redirectAddress(), mustQuery(t, link.pageURL()).Get("redirect_uri"))

	done := make(chan error, 1)

	go func() { done <- link.wait(t.Context()) }()

	back := browse(t, fake, link)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, back, http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.NoError(t, <-done)
	assert.Equal(t, "nick", link.username())
	require.NoError(t, link.paste(t.Context(), back), "a paste after approval changes nothing")
}

// TestLinkPaste covers the browser on another machine. A pasted address from another sign-in or
// without a code is refused. The right one approves the sign-in while a wait runs, and the wait
// then ends without an error.
func TestLinkPaste(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	link := startLink(t, fake)
	waiting := make(chan error, 1)

	go func() { waiting <- link.wait(t.Context()) }()

	back := browse(t, fake, link)

	state := link.paste(t.Context(), link.redirectAddress()+"?code=x&state=other")
	require.ErrorIs(t, state, signin.ErrOtherSignIn)
	require.ErrorContains(t, state, "its state does not match")
	noCode := link.paste(t.Context(), link.redirectAddress()+"?state="+mustQuery(t, back).Get("state"))
	require.ErrorIs(t, noCode, signin.ErrOtherSignIn)
	require.ErrorContains(t, noCode, "the address holds no sign-in code")
	elsewhere := link.paste(t.Context(), "http://127.0.0.1:1/elsewhere")
	require.ErrorIs(t, elsewhere, signin.ErrBadRedirect)
	require.ErrorContains(t, elsewhere, "the address is not the sign-in's redirect address")

	require.NoError(t, link.paste(t.Context(), back))

	select {
	case err := <-waiting:
		require.NoError(t, err, "the paste ends the wait")
	case <-time.After(5 * time.Second):
		t.Fatal("the wait did not end")
	}

	assert.Equal(t, "nick", link.username())
}

// TestLinkPasteAlone covers a sign-in whose redirect address another program holds, which it says.
// A wait waits for the paste alone, which approves the sign-in.
func TestLinkPasteAlone(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	held := startLink(t, fake)
	address := mustURL(t, held.redirectAddress()).Host

	link, err := startAt(t.Context(), fake.Client(), "", secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret), address)
	require.NoError(t, err)

	require.Error(t, link.listening())
	assert.Equal(t, held.redirectAddress(), link.redirectAddress())

	waiting := make(chan error, 1)

	go func() { waiting <- link.wait(t.Context()) }()

	require.NoError(t, link.paste(t.Context(), browse(t, fake, link)))
	require.NoError(t, <-waiting)
	require.NoError(t, link.Close())
}

// TestLinkRefusals covers a sign-in without an app, one the user refuses, and a wait whose
// context ends.
func TestLinkRefusals(t *testing.T) {
	t.Parallel()

	_, err := startAt(t.Context(), http.DefaultClient, "", secrets.New(" "), secrets.New("secret"), "127.0.0.1:0")
	require.ErrorIs(t, err, errNoClient)

	fake := soundcloudtest.New(t, &soundcloudtest.Options{Deny: true})
	link := startLink(t, fake)

	denied := link.paste(t.Context(), browse(t, fake, link))
	require.ErrorIs(t, denied, signin.ErrDenied)
	require.ErrorContains(t, denied, "the sign-in was refused on SoundCloud")

	_, _, err = link.credentials(t.Context())
	require.ErrorIs(t, err, errNotApproved)

	alone, err := startAt(t.Context(), fake.Client(), "", secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret), "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, alone.Close())

	alone.listener = nil

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, alone.wait(ctx), context.Canceled)

	listening := startLink(t, fake)

	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, listening.wait(ctx), context.Canceled)
}

// mustQuery parses an address and returns its query.
//
// Parameters:
//   - t: the test.
//   - raw: the address.
//
// Returns:
//   - url.Values: the query.
func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()

	return mustURL(t, raw).Query()
}

// mustURL parses an address.
//
// Parameters:
//   - t: the test.
//   - raw: the address.
//
// Returns:
//   - *url.URL: the parsed address.
func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(raw)
	require.NoError(t, err)

	return parsed
}

// storedRefreshOf returns the refresh token the store keeps for an account.
//
// Parameters:
//   - t: the test.
//   - creds: the credential store.
//   - acct: the account.
//
// Returns:
//   - string: the token.
func storedRefreshOf(t *testing.T, creds secrets.Store, acct *accounts.Account) string {
	t.Helper()

	value, err := creds.Get(t.Context(), secrets.Item(acct.ID, signin.FieldRefreshToken))
	require.NoError(t, err)

	return value.Reveal()
}

// TestStartAgain covers a new sign-in with the app an account keeps, which listens where the
// account's redirect address says, and an account whose app the store does not have.
func TestStartAgain(t *testing.T) {
	t.Parallel()

	fake, acct := soundcloudtest.New(t, nil), testAccount()
	acct.Extra[extraRedirect] = "http://127.0.0.1:0/callback"

	link, err := startAgain(t.Context(), fake.Client(), "", signedIn(t, fake), &acct)
	require.NoError(t, err)

	t.Cleanup(func() { _ = link.Close() })

	require.NoError(t, link.listening())

	_, err = startAgain(t.Context(), fake.Client(), "", secretstest.NewMemory(), &acct)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

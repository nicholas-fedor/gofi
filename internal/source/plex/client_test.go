// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
)

// TestRedirectsKeepTheToken covers the token staying on the server it was meant for. A redirect
// of a server or of plex.tv to another server reaches nothing and fails with
// [httpx.ErrUnsafeRedirect]. That holds over plain http and from https to plain http. A
// redirect on the same server is followed. The client passed in keeps following redirects
// anywhere.
func TestRedirectsKeepTheToken(t *testing.T) {
	t.Parallel()

	token := secrets.New(testServerToken)

	for _, start := range []func(*testing.T, string, int) *httptest.Server{
		httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
	} {
		rec := httpxtest.NewRecorder(t)
		origin := start(t, rec.URL(), http.StatusFound)

		pms, err := NewMediaServer(origin.Client(), origin.URL, testClient, token)
		require.NoError(t, err)

		_, _, err = pms.Identity(t.Context())
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)

		tv, err := NewTV(origin.Client(), origin.URL, testClient)
		require.NoError(t, err)

		_, err = tv.Servers(t.Context(), token)
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)
		assert.NotContains(t, err.Error(), testServerToken)
		assert.Empty(t, rec.Requests(), "the other server never hears from gofi")

		// The same redirect without the guard carries the token over, so the test can fail.
		leaks := httpxtest.NewRecorder(t)
		leaky := start(t, leaks.URL(), http.StatusFound)

		unguarded, err := NewMediaServer(leaky.Client(), leaky.URL, testClient, token)
		require.NoError(t, err)

		unguarded.http = leaky.Client()
		_, _, _ = unguarded.Identity(t.Context())
		assert.True(t, leaks.Carried(testServerToken))

		resp, err := origin.Client().Get(origin.URL + "/identity") //nolint:noctx // A plain GET checks the shared client.
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Len(t, rec.Requests(), 1, "the shared client still follows redirects anywhere")
	}

	moved := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/moved/identity" {
			http.Redirect(resp, req, "/identity", http.StatusFound)

			return
		}

		resp.Header().Set("Content-Type", "application/json")
		_, _ = resp.Write([]byte(`{"MediaContainer":{"machineIdentifier":"origin"}}`))
	}))
	t.Cleanup(moved.Close)

	pms, err := NewMediaServer(moved.Client(), moved.URL+"/moved", testClient, token)
	require.NoError(t, err)

	machine, _, err := pms.Identity(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "origin", machine, "a redirect on the same server is followed")
}

// TestTokenStaysOffPublicHTTP covers every kind of request refusing to carry a token over plain
// http to a public address or a host name. The refusal comes before anything is sent. Https
// anywhere and plain http to a private network address carry the token. Requests without a
// token, such as a new PIN, go anywhere.
func TestTokenStaysOffPublicHTTP(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := secrets.New(testServerToken)

	for _, address := range []string{
		"http://203.0.113.7:32400", "http://plex.example.com:32400", "http://[2001:db8::7]:32400",
	} {
		rec := newRecorder()

		pms, err := NewMediaServer(rec.client(), address, testClient, token)
		require.NoError(t, err)

		_, _, err = pms.Identity(ctx)
		require.ErrorIs(t, err, ErrInsecure, address)
		assert.NotContains(t, err.Error(), testServerToken)

		_, err = pms.MusicSections(ctx)
		require.ErrorIs(t, err, ErrInsecure, address)

		_, err = pms.Stream(ctx, "/library/parts/7/1700000000/file.flac")
		require.ErrorIs(t, err, ErrInsecure, address)

		_, err = pms.Thumb(ctx, "320")
		require.ErrorIs(t, err, ErrInsecure, address)

		_, err = pms.Transient(ctx)
		require.ErrorIs(t, err, ErrInsecure, address)

		tv, err := NewTV(rec.client(), address, testClient)
		require.NoError(t, err)

		_, err = tv.Servers(ctx, token)
		require.ErrorIs(t, err, ErrInsecure, address)

		assert.Empty(t, rec.sent(), "nothing reaches %s", address)

		_, err = tv.CreatePIN(ctx)
		require.ErrorIs(t, err, ErrBadResponse, "a request without a token goes, and the recorder is no plex.tv")
		require.Len(t, rec.sent(), 1)
		assert.Empty(t, rec.sent()[0].token)
	}

	for _, address := range []string{
		"http://192.168.1.5:32400", "http://10.0.0.5:32400", "http://[fd00::5]:32400", "http://127.0.0.1:32400",
		"https://203-0-113-7.abc123.plex.direct:32400", "https://plex.example.com",
	} {
		rec := newRecorder()

		pms, err := NewMediaServer(rec.client(), address, testClient, token)
		require.NoError(t, err)

		machine, _, err := pms.Identity(ctx)
		require.NoError(t, err, address)
		assert.Equal(t, testMachine, machine)

		requests := rec.sent()
		require.Len(t, requests, 1)
		assert.Equal(t, testServerToken, requests[0].token, "the token reaches %s", address)
		assertNoPlainPublicToken(t, requests)
	}
}

// TestSecure covers which addresses a token may travel to.
func TestSecure(t *testing.T) {
	t.Parallel()

	// tests lists each address and whether a token may travel to it.
	tests := []struct {
		// address is the address.
		address string
		// want is whether a token may travel to it.
		want bool
	}{
		{address: "https://plex.tv", want: true},
		{address: "https://203-0-113-7.abc123.plex.direct:32400", want: true},
		{address: "http://192.168.1.5:32400", want: true},
		{address: "http://[fe80::1%25eth0]:32400", want: true},
		{address: "http://100.101.102.103:32400", want: true},
		{address: "http://203.0.113.7:32400", want: false},
		{address: "http://100.128.0.1:32400", want: false},
		{address: "http://den.local:32400", want: false},
		{address: "ftp://192.168.1.5", want: false},
	}

	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			t.Parallel()

			target, err := url.Parse(test.address)
			require.NoError(t, err)
			assert.Equal(t, test.want, secure(target))
		})
	}
}

// TestHeaders covers gofi's identity on every request: its client ID, its name and the build's
// version, with the token only when there is one.
func TestHeaders(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://plex.example/library/sections", nil)
	identity{clientID: testClient}.headers(req, secrets.Secret{})

	assert.Equal(t, testClient, req.Header.Get("X-Plex-Client-Identifier"))
	assert.Equal(t, "gofi", req.Header.Get("X-Plex-Product"))
	assert.Equal(t, build.Version(), req.Header.Get("X-Plex-Version"))
	assert.Empty(t, req.Header.Get("X-Plex-Token"))

	identity{clientID: testClient}.headers(req, secrets.New("tok"))
	assert.Equal(t, "tok", req.Header.Get("X-Plex-Token"))
}

// TestErrorsSignIn covers which of Plex's failures a new sign-in fixes. It fixes a token that
// renewing could not fix and an address the token may not travel to. It does not fix a request
// refused for its token, which the token still works for. Nor does it fix an unreachable
// server, a missing item or a response that is not Plex's.
func TestErrorsSignIn(t *testing.T) {
	t.Parallel()

	for err, signIn := range map[error]bool{
		ErrExpired: true, ErrInsecure: true, ErrForbidden: false, ErrUnreachable: false, ErrNotFound: false,
		ErrBadResponse: false,
	} {
		assert.Equal(t, signIn, errors.Is(fmt.Errorf("sections: %w", err), source.ErrSignIn), "%v", err)
	}
}

// TestPlexErrorsStatus covers the status a Plex failure gives its source: signed out of plex.tv
// asks to sign in again, and a server that refuses transient tokens counts as offline.
func TestPlexErrorsStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, source.StatusSignIn, source.StatusOf(fmt.Errorf("den: %w", plexkind.ErrSignedOut)))
	assert.Equal(t, source.StatusOffline, source.StatusOf(ErrForbidden))
}

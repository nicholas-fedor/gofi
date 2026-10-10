// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestGuardedRedirects covers the token staying on the server it was meant for: a redirect to
// another host is not followed, so that host never sees the token, while a redirect on the same
// host still is. The client passed in keeps following redirects anywhere.
func TestGuardedRedirects(t *testing.T) {
	t.Parallel()

	var leaked atomic.Int32

	other := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Plex-Token") != "" {
			leaked.Add(1)
		}

		resp.Header().Set("Content-Type", "application/json")
		_, _ = resp.Write([]byte(`{"MediaContainer":{"machineIdentifier":"other"}}`))
	}))
	t.Cleanup(other.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/away/identity":
			http.Redirect(resp, req, other.URL+"/identity", http.StatusFound)
		case "/moved/identity":
			http.Redirect(resp, req, "/identity", http.StatusFound)
		case "/identity":
			resp.Header().Set("Content-Type", "application/json")
			_, _ = resp.Write([]byte(`{"MediaContainer":{"machineIdentifier":"origin"}}`))
		default:
			resp.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(origin.Close)

	client := &http.Client{Transport: nil, CheckRedirect: nil, Jar: nil, Timeout: 0}

	away, err := NewServer(client, origin.URL+"/away", "client-1", secrets.New("secret-token"))
	require.NoError(t, err)

	_, _, err = away.Identity(t.Context())
	require.ErrorIs(t, err, ErrBadResponse, "the redirect to another host is not followed")
	assert.Zero(t, leaked.Load(), "the other host never sees the token")

	moved, err := NewServer(client, origin.URL+"/moved", "client-1", secrets.New("secret-token"))
	require.NoError(t, err)

	machine, _, err := moved.Identity(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "origin", machine, "a redirect on the same host is followed")

	resp, err := client.Get(origin.URL + "/away/identity") //nolint:noctx // A plain GET checks the shared client.
	require.NoError(t, err)

	_ = resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "the shared client still follows redirects anywhere")
}

// TestTokenStaysOffPublicHTTP covers every kind of request refusing to carry a token over plain
// http to a public address or a host name before anything is sent, while https anywhere and
// plain http to a private network address carry it, and requests without a token, such as a
// new PIN, go anywhere.
func TestTokenStaysOffPublicHTTP(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	token := secrets.New(testServerToken)

	for _, address := range []string{
		"http://203.0.113.7:32400", "http://plex.example.com:32400", "http://[2001:db8::7]:32400",
	} {
		rec := newRecorder()

		pms, err := NewServer(rec.client(), address, testClient, token)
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

		pms, err := NewServer(rec.client(), address, testClient, token)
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
		{address: "http://203.0.113.7:32400", want: false},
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

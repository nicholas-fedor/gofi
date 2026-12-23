// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errFake is the transport failure the tests use.
var errFake = errors.New("connection reset")

// TestRedact covers a URL error losing its query, fragment, and user info, and other errors passing
// through unchanged.
func TestRedact(t *testing.T) {
	t.Parallel()

	err := &url.Error{Op: "Get", URL: "https://me:pw@music.example/rest/ping?u=me&t=abc&s=def#x", Err: errFake}

	redacted := Redact(err)
	assert.Equal(t, `Get "https://music.example/rest/ping": connection reset`, redacted.Error())
	require.ErrorIs(t, redacted, errFake)

	assert.Equal(t, errFake, Redact(errFake))
	require.NoError(t, Redact(nil))
	assert.Equal(t, "(url)", RedactURL("://bad"))
}

// TestNewClient covers the client completing a request to a server.
func TestNewClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := NewClient().Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestRedactHost covers cutting the URL of a url.Error to its host, a link with no host, and other
// errors, which are left alone.
func TestRedactHost(t *testing.T) {
	t.Parallel()

	inner := errors.New("connection reset")
	urlErr := &url.Error{Op: "Get", URL: "https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET", Err: inner}

	redacted := RedactHost(fmt.Errorf("read: %w", urlErr))
	assert.NotContains(t, redacted.Error(), "SECRET")
	assert.NotContains(t, redacted.Error(), "videoplayback")
	require.ErrorIs(t, redacted, inner)

	plain := errors.New("plain")
	assert.Same(t, plain, RedactHost(plain))
	require.NoError(t, RedactHost(nil))
	assert.Equal(t, "(link)", HostOf("no-host:"))
}

// TestProxied covers the addresses a client sends through a proxy, which its transport decides. A
// client without a proxy or with another kind of transport sends none through one.
func TestProxied(t *testing.T) {
	t.Parallel()

	media := &url.URL{Scheme: "https", Host: "media.example"}
	proxied := &http.Client{Transport: &http.Transport{Proxy: func(req *http.Request) (*url.URL, error) {
		if req.URL.Host != media.Host {
			return nil, nil //nolint:nilnil // A transport reads this as no proxy.
		}

		return &url.URL{Scheme: "http", Host: "proxy.example:3128"}, nil
	}}}

	assert.True(t, Proxied(proxied, media))
	assert.False(t, Proxied(proxied, &url.URL{Scheme: "https", Host: "direct.example"}))
	assert.False(t, Proxied(&http.Client{Transport: &http.Transport{}}, media))
	assert.False(t, Proxied(&http.Client{}, media))
}

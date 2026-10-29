// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// visit sends the browser's request to the listener and returns its status and page.
//
// Parameters:
//   - t: the test.
//   - method: the method.
//   - target: the address.
//   - form: the posted form, or nil.
//
// Returns:
//   - int: the status.
//   - string: the page.
func visit(t *testing.T, method, target string, form url.Values) (int, string) {
	t.Helper()

	var body io.Reader = http.NoBody
	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(t.Context(), method, target, body)
	require.NoError(t, err)

	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	page, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, string(page)
}

// waitFor runs a listener's wait on its own goroutine.
//
// Parameters:
//   - ctx: bounds the wait.
//   - ln: the listener.
//   - state: the sign-in's state.
//
// Returns:
//   - <-chan callback: receives the outcome.
func waitFor(ctx context.Context, ln *Listener, state string) <-chan callback {
	got := make(chan callback, 1)

	go func() {
		code, err := ln.Wait(ctx, state)
		got <- callback{err: err, code: code}
	}()

	return got
}

// TestListenerWait covers the browser reaching the listener:
//   - a request off the redirect path, such as the favicon, gets 404 and the wait goes on.
//   - the redirect path's request gives the code and a page that repeats nothing it brought.
//   - the listener closes after it.
func TestListenerWait(t *testing.T) {
	t.Parallel()

	// A port of its own, so no other listener takes it once this one closes.
	address, err := soundcloudtest.ListenAddress(t.Context())
	require.NoError(t, err)

	ln, err := Listen(t.Context(), address)
	require.NoError(t, err)

	t.Cleanup(func() { _ = ln.Close() })

	redirect := ln.Redirect()
	assert.Equal(t, "http", redirect.Scheme)
	assert.Equal(t, soundcloudkind.CallbackPath, redirect.Path)
	assert.Equal(t, address, redirect.Host)

	got := waitFor(t.Context(), ln, "STATE1")

	status, _ := visit(t, http.MethodGet, "http://"+redirect.Host+"/favicon.ico", nil)
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = visit(t, http.MethodPut, redirect.String(), nil)
	assert.Equal(t, http.StatusMethodNotAllowed, status)

	status, page := visit(t, http.MethodGet, redirect.String()+"?code=sc-code-9&state=STATE1", nil)
	assert.Equal(t, http.StatusOK, status)
	assert.NotContains(t, page, "sc-code-9")

	result := <-got
	require.NoError(t, result.err)
	assert.Equal(t, "sc-code-9", result.code.Reveal())

	var dialer net.Dialer

	_, err = dialer.DialContext(t.Context(), "tcp", redirect.Host)
	require.Error(t, err, "the listener closed")
	require.NoError(t, ln.Close(), "closing again does nothing")
}

// TestListenerRefuses covers a request on the redirect path that brings another state or none.
// It gets a page that names no reason, and the wait goes on to the request that brings the
// sign-in's state. It also covers a posted redirect that brings the code in its form, and a
// wait whose context ends first. Its listener binds port 0, and the redirect names the port bound.
func TestListenerRefuses(t *testing.T) {
	t.Parallel()

	ln, err := Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)
	assert.NotEqual(t, "127.0.0.1:0", ln.Redirect().Host, "the redirect names the bound port")

	got := waitFor(t.Context(), ln, "STATE1")

	status, page := visit(t, http.MethodGet, ln.Redirect().String()+"?code=c&state=OTHER&error_description=evil", nil)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.NotContains(t, page, "evil")

	status, _ = visit(t, http.MethodGet, ln.Redirect().String()+"?error=access_denied", nil)
	assert.Equal(t, http.StatusBadRequest, status)

	select {
	case early := <-got:
		require.FailNow(t, "a request of another sign-in ended the wait", "%v", early.err)
	default:
	}

	status, _ = visit(t, http.MethodGet, ln.Redirect().String()+"?code=c1&state=STATE1", nil)
	assert.Equal(t, http.StatusOK, status)

	first := <-got
	require.NoError(t, first.err)
	assert.Equal(t, "c1", first.code.Reveal())

	posted, err := Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)

	got = waitFor(t.Context(), posted, "STATE2")

	status, _ = visit(t, http.MethodPost, posted.Redirect().String(), url.Values{"code": {"c2"}, "state": {"STATE2"}})
	assert.Equal(t, http.StatusOK, status)

	result := <-got
	require.NoError(t, result.err)
	assert.Equal(t, "c2", result.code.Reveal())

	quiet, err := Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	got = waitFor(ctx, quiet, "STATE3")

	cancel()
	require.ErrorIs(t, (<-got).err, context.Canceled)
}

// TestListen covers the addresses a listener binds: a loopback one alone, and not one another
// listener holds.
func TestListen(t *testing.T) {
	t.Parallel()

	_, err := Listen(t.Context(), "0.0.0.0:0")
	require.ErrorIs(t, err, ErrNotLoopback)

	_, err = Listen(t.Context(), "localhost")
	require.Error(t, err)

	held, err := Listen(t.Context(), "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() { _ = held.Close() })

	_, err = Listen(t.Context(), held.Redirect().Host)
	require.Error(t, err)

	empty := callback{err: nil, code: secrets.Secret{}}
	assert.True(t, empty.code.Empty())
}

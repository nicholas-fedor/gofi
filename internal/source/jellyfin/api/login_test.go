// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestLogIn covers a password login, which reports the server and its version. It also covers a
// login that fails for a refused password or an address that is not http or https.
func TestLogIn(t *testing.T) {
	t.Parallel()

	server, ctx := jellyfintest.NewSignIn(t, 0), t.Context()

	login, err := LogIn(ctx, server.URL, "dev-1", "nick", secrets.New(jellyfintest.ServerPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, jellyfintest.SignInToken, login.Auth.Token.Reveal())
	assert.Equal(t, "user-9", login.Auth.UserID)
	assert.Equal(t, "10.11.0", login.Info.Version)
	assert.Equal(t, "dev-1", login.DeviceID)

	_, err = LogIn(ctx, server.URL, "dev-1", "nick", secrets.New("wrong"), httpx.NewClient())
	require.ErrorIs(t, err, errBadCredentials)

	_, err = LogIn(ctx, "jf.example", "dev-1", "nick", secrets.New(jellyfintest.ServerPassword), httpx.NewClient())
	require.ErrorIs(t, err, errBadURL)

	_, err = StartQuickConnect(ctx, "jf.example", "dev-1", httpx.NewClient())
	require.ErrorIs(t, err, errBadURL)
}

// TestServerQuickConnect covers a Quick Connect sign-in. It gives a code, a wait that checks until
// the user approves it, and a login tied to the device that started it. A wait whose context ends
// stops.
func TestServerQuickConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	qc, err := StartQuickConnect(ctx, jellyfintest.NewSignIn(t, 2).URL, "dev-2", httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, jellyfintest.SignInCode, qc.Code())

	login, err := qc.Wait(ctx, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, jellyfintest.SignInToken, login.Auth.Token.Reveal())
	assert.Equal(t, "dev-2", login.DeviceID)
	assert.Equal(t, "den", login.Info.Name)

	slow, err := StartQuickConnect(ctx, jellyfintest.NewSignIn(t, 1000).URL, "dev-3", httpx.NewClient())
	require.NoError(t, err)

	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()

	_, err = slow.Wait(short, time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// quickConnectFake is a Jellyfin server whose Quick Connect approves its code after a set number of
// checks, and only for the device that started it.
type quickConnectFake struct {
	// server is the HTTP server.
	server *httptest.Server
	// checksLeft is how many checks stay pending before approval.
	checksLeft int
	// enabled reports whether Quick Connect is on.
	enabled bool
	// mu guards checksLeft.
	mu sync.Mutex
}

// The fake's Quick Connect values.
const (
	// qcSecret is the secret the fake hands out.
	qcSecret = "qc-secret-1"
	// qcCode is the code the fake hands out.
	qcCode = "482193"
)

// newQuickConnectFake starts the fake, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - checks: how many checks stay pending before approval.
//   - enabled: whether Quick Connect is on.
//
// Returns:
//   - *quickConnectFake: the fake.
func newQuickConnectFake(t *testing.T, checks int, enabled bool) *quickConnectFake {
	t.Helper()

	fake := &quickConnectFake{server: nil, checksLeft: checks, enabled: enabled, mu: sync.Mutex{}}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// serve answers the Quick Connect calls.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *quickConnectFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !strings.Contains(r.Header.Get("Authorization"), `DeviceId="`+jellyfintest.ServerDevice+`"`) {
		http.Error(w, "missing device", http.StatusBadRequest)

		return
	}

	switch {
	case r.URL.Path == quickConnectEnabledPath:
		writeJSON(w, strconv.FormatBool(f.enabled))
	case !f.enabled:
		w.WriteHeader(http.StatusUnauthorized)
	case r.URL.Path == quickConnectInitiatePath && r.Method == http.MethodPost:
		writeJSON(w, `{"Secret":"`+qcSecret+`","Code":"`+qcCode+`","Authenticated":false}`)
	case r.URL.Path == quickConnectStatePath && r.URL.Query().Get("secret") == qcSecret:
		approved := f.checksLeft <= 0
		f.checksLeft--

		writeJSON(w, `{"Secret":"`+qcSecret+`","Code":"`+qcCode+`","Authenticated":`+strconv.FormatBool(approved)+`}`)
	case r.URL.Path == quickConnectAuthPath && f.checksLeft < 0:
		writeJSON(w, `{"User":{"Id":"`+jellyfintest.CatalogUserID+`","Name":"Nick"},"AccessToken":"`+jellyfintest.ServerToken+`"}`)
	default:
		w.WriteHeader(http.StatusUnauthorized)
	}
}

// handlerServer starts a server that runs one handler, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - handle: the handler.
//
// Returns:
//   - *httptest.Server: the server.
func handlerServer(t *testing.T, handle http.HandlerFunc) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)

	return server
}

// noToken returns the empty token of a client that has not signed in.
//
// Returns:
//   - secrets.Secret: the empty token.
func noToken() secrets.Secret {
	return secrets.Secret{}
}

// TestQuickConnect covers a sign-in. It covers the code to show and checks pending until the
// user approves it. The approved sign-in is traded for a token the client then sends.
func TestQuickConnect(t *testing.T) {
	t.Parallel()

	fake := newQuickConnectFake(t, 1, true)
	client, err := New(fake.server.URL, jellyfintest.ServerDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	ctx := t.Context()

	qc, err := client.initiateQuickConnect(ctx)
	require.NoError(t, err)
	assert.Equal(t, qcCode, qc.Code)
	assert.Equal(t, qcSecret, qc.Secret.Reveal())

	_, err = client.finishQuickConnect(ctx, &qc)
	require.ErrorIs(t, err, errBadCredentials, "a sign-in not approved yet trades for nothing")

	approved, err := client.checkQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.False(t, approved)

	approved, err = client.checkQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.True(t, approved)

	login, err := client.finishQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.Equal(t, jellyfintest.ServerToken, login.Token.Reveal())
	assert.Equal(t, jellyfintest.CatalogUserID, login.UserID)
	assert.Contains(t, client.authorization(), `Token="`+jellyfintest.ServerToken+`"`)
}

// TestQuickConnectOff covers a server with Quick Connect turned off, whose start and checks fail
// with an error matching [signin.ErrMethodOff].
func TestQuickConnectOff(t *testing.T) {
	t.Parallel()

	fake := newQuickConnectFake(t, 0, false)
	client, err := New(fake.server.URL, jellyfintest.ServerDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = client.initiateQuickConnect(t.Context())
	require.ErrorIs(t, err, errQuickConnectOff)

	_, err = client.checkQuickConnect(t.Context(), &quickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, errQuickConnectOff)
}

// TestQuickConnectBadReplies covers a server whose start names no code and whose trade names no
// token.
//
// Each fails as a response that is not Jellyfin's, as does a server that refuses to start.
func TestQuickConnectBadReplies(t *testing.T) {
	t.Parallel()

	server := handlerServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case quickConnectEnabledPath:
			writeJSON(w, "true")
		case quickConnectInitiatePath:
			writeJSON(w, `{"Secret":"","Code":""}`)
		default:
			writeJSON(w, `{"AccessToken":""}`)
		}
	})

	client, err := New(server.URL, jellyfintest.ServerDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = client.initiateQuickConnect(t.Context())
	require.ErrorIs(t, err, errBadResponse)

	_, err = client.finishQuickConnect(t.Context(), &quickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, errBadResponse)

	refusing := handlerServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == quickConnectEnabledPath {
			writeJSON(w, "true")

			return
		}

		w.WriteHeader(http.StatusForbidden)
	})

	other, err := New(refusing.URL, jellyfintest.ServerDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = other.initiateQuickConnect(t.Context())
	require.ErrorIs(t, err, errQuickConnectOff)

	broken := handlerServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	failing, err := New(broken.URL, jellyfintest.ServerDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = failing.initiateQuickConnect(t.Context())
	require.ErrorIs(t, err, errBadResponse)

	_, err = failing.checkQuickConnect(t.Context(), &quickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, errBadResponse)

	_, err = failing.finishQuickConnect(t.Context(), &quickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, errBadResponse)
}

// TestQuickConnectOffCategory covers Quick Connect turned off reading as a sign-in method the
// server has off.
func TestQuickConnectOffCategory(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, errQuickConnectOff, signin.ErrMethodOff)
}

// TestJellyfinSignIns covers the client's sign-ins against the end-to-end Jellyfin fake:
//   - a wrong password is refused.
//   - a right one hands out the token the server then accepts.
//   - a revoked token is refused.
//   - a Quick Connect sign-in stays pending until approved, for its own secret only, and then hands
//     out a new token.
func TestJellyfinSignIns(t *testing.T) {
	t.Parallel()

	server := jellyfintest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	client, err := New(server.URL(), "e2e-device", secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)

	ctx := t.Context()

	_, err = client.authenticate(ctx, server.User, secrets.New("wrong"))
	require.ErrorIs(t, err, errBadCredentials)

	login, err := client.authenticate(ctx, server.User, secrets.New(server.Password))
	require.NoError(t, err)
	assert.Equal(t, server.Token(), login.Token.Reveal())

	info, err := client.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, Info{Name: "E2e", Version: "10.11.0"}, info)

	server.Revoke()

	_, err = client.Info(ctx)
	require.ErrorIs(t, err, errBadCredentials)

	qc, err := client.initiateQuickConnect(ctx)
	require.NoError(t, err)
	assert.Equal(t, server.Code, qc.Code)

	approved, err := client.checkQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.False(t, approved)

	_, err = client.finishQuickConnect(ctx, &qc)
	require.ErrorIs(t, err, errBadCredentials, "a sign-in not approved yet is refused")

	_, err = client.checkQuickConnect(ctx, &quickConnectCode{Secret: secrets.New("other"), Code: ""})
	require.ErrorIs(t, err, ErrNotFound)

	server.Approve()

	approved, err = client.checkQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.True(t, approved)

	again, err := client.finishQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.NotEqual(t, login.Token.Reveal(), again.Token.Reveal())
	assert.Equal(t, server.Token(), again.Token.Reveal())

	_, err = client.Info(ctx)
	require.NoError(t, err)
}

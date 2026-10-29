// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// quickConnectFake is a Jellyfin server whose Quick Connect approves its code after a number of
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

	if !strings.Contains(r.Header.Get("Authorization"), `DeviceId="`+testDevice+`"`) {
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
		writeJSON(w, `{"User":{"Id":"`+testUserID+`","Name":"Nick"},"AccessToken":"`+testToken+`"}`)
	default:
		w.WriteHeader(http.StatusUnauthorized)
	}
}

// handlerServer starts a server that answers with handle, closed when the test ends.
func handlerServer(t *testing.T, handle http.HandlerFunc) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)

	return server
}

// noToken returns the empty token of a client that has not signed in.
func noToken() secrets.Secret {
	return secrets.Secret{}
}

// TestQuickConnect covers a sign-in. It covers the code to show and checks pending until the
// user approves it. The approved sign-in is traded for a token the client then sends.
func TestQuickConnect(t *testing.T) {
	t.Parallel()

	fake := newQuickConnectFake(t, 1, true)
	client, err := New(fake.server.URL, testDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	ctx := t.Context()

	qc, err := client.StartQuickConnect(ctx)
	require.NoError(t, err)
	assert.Equal(t, qcCode, qc.Code)
	assert.Equal(t, qcSecret, qc.Secret.Reveal())

	_, err = client.FinishQuickConnect(ctx, &qc)
	require.ErrorIs(t, err, ErrBadCredentials, "a sign-in not approved yet trades for nothing")

	approved, err := client.CheckQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.False(t, approved)

	approved, err = client.CheckQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.True(t, approved)

	login, err := client.FinishQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.Equal(t, testToken, login.Token.Reveal())
	assert.Equal(t, testUserID, login.UserID)
	assert.Contains(t, client.authorization(), `Token="`+testToken+`"`)
}

// TestQuickConnectOff covers a server with Quick Connect turned off, whose start and checks
// fail with [ErrQuickConnectOff].
func TestQuickConnectOff(t *testing.T) {
	t.Parallel()

	fake := newQuickConnectFake(t, 0, false)
	client, err := New(fake.server.URL, testDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = client.StartQuickConnect(t.Context())
	require.ErrorIs(t, err, ErrQuickConnectOff)

	_, err = client.CheckQuickConnect(t.Context(), &QuickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, ErrQuickConnectOff)
}

// TestQuickConnectBadReplies covers a server whose start names no code and whose trade names
// no token. Both fail with [ErrBadResponse]. It also covers a server that refuses to start.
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

	client, err := New(server.URL, testDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = client.StartQuickConnect(t.Context())
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = client.FinishQuickConnect(t.Context(), &QuickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, ErrBadResponse)

	refusing := handlerServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == quickConnectEnabledPath {
			writeJSON(w, "true")

			return
		}

		w.WriteHeader(http.StatusForbidden)
	})

	other, err := New(refusing.URL, testDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = other.StartQuickConnect(t.Context())
	require.ErrorIs(t, err, ErrQuickConnectOff)

	broken := handlerServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	failing, err := New(broken.URL, testDevice, noToken(), httpx.NewClient())
	require.NoError(t, err)

	_, err = failing.StartQuickConnect(t.Context())
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = failing.CheckQuickConnect(t.Context(), &QuickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = failing.FinishQuickConnect(t.Context(), &QuickConnectCode{Secret: noToken(), Code: ""})
	require.ErrorIs(t, err, ErrBadResponse)
}

// TestQuickConnectOffCategory covers Quick Connect turned off reading as a sign-in method the
// server has off.
func TestQuickConnectOffCategory(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, ErrQuickConnectOff, signin.ErrMethodOff)
}

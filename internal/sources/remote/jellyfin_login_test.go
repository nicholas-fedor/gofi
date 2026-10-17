// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// signInFake is a Jellyfin server that takes nick's password or a Quick Connect approved after
// a number of checks, and names itself.
type signInFake struct {
	// checksLeft is how many Quick Connect checks stay pending before approval.
	checksLeft int
	// mu guards checksLeft.
	mu sync.Mutex
}

// The sign-in fake's account.
const (
	// signInPassword is nick's password.
	signInPassword = "correct horse"
	// signInToken is the token every sign-in brings.
	signInToken = "jf-token-9"
	// signInCode is the Quick Connect code.
	signInCode = "482193"
)

// newSignInFake starts the fake, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - checks: how many Quick Connect checks stay pending.
//
// Returns:
//   - *httptest.Server: the server.
func newSignInFake(t *testing.T, checks int) *httptest.Server {
	t.Helper()

	fake := &signInFake{checksLeft: checks, mu: sync.Mutex{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)

	return server
}

// serve answers the sign-in calls and the server's description.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *signInFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	authorized := `{"User":{"Id":"user-9","Name":"nick"},"AccessToken":"` + signInToken + `"}`

	switch r.URL.Path {
	case "/Users/AuthenticateByName":
		var body map[string]string

		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["Pw"] != signInPassword {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(authorized))
	case "/QuickConnect/Enabled":
		_, _ = w.Write([]byte("true"))
	case "/QuickConnect/Initiate":
		_, _ = w.Write([]byte(`{"Secret":"qc-1","Code":"` + signInCode + `"}`))
	case "/QuickConnect/Connect":
		approved := f.checksLeft <= 0
		f.checksLeft--

		_, _ = w.Write([]byte(`{"Authenticated":` + map[bool]string{true: "true", false: "false"}[approved] + `}`))
	case "/Users/AuthenticateWithQuickConnect":
		_, _ = w.Write([]byte(authorized))
	case "/System/Info":
		if !strings.Contains(r.Header.Get("Authorization"), signInToken) {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.11.0"}`))
	default:
		http.NotFound(w, r)
	}
}

// TestLoginJellyfin covers a password login, which names the server and its version, and the
// ways it fails: a refused password and an address that is not http or https.
func TestLoginJellyfin(t *testing.T) {
	t.Parallel()

	server, ctx := newSignInFake(t, 0), t.Context()

	login, err := LoginJellyfin(ctx, server.URL, "dev-1", "nick", secrets.New(signInPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, signInToken, login.Login.Token.Reveal())
	assert.Equal(t, "user-9", login.Login.UserID)
	assert.Equal(t, "10.11.0", login.Server.Version)
	assert.Equal(t, "dev-1", login.DeviceID)

	_, err = LoginJellyfin(ctx, server.URL, "dev-1", "nick", secrets.New("wrong"), httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)

	_, err = LoginJellyfin(ctx, "jf.example", "dev-1", "nick", secrets.New(signInPassword), httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadURL)

	_, err = StartJellyfinQuickConnect(ctx, "jf.example", "dev-1", httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadURL)
}

// TestJellyfinQuickConnect covers a Quick Connect sign-in: its code, a wait that checks until
// the user approves it, and the login it brings, tied to the device that started it. A wait
// whose context ends stops.
func TestJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	qc, err := StartJellyfinQuickConnect(ctx, newSignInFake(t, 2).URL, "dev-2", httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, signInCode, qc.Code())

	login, err := qc.Wait(ctx, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, signInToken, login.Login.Token.Reveal())
	assert.Equal(t, "dev-2", login.DeviceID)
	assert.Equal(t, "den", login.Server.Name)

	slow, err := StartJellyfinQuickConnect(ctx, newSignInFake(t, 1000).URL, "dev-3", httpx.NewClient())
	require.NoError(t, err)

	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()

	_, err = slow.Wait(short, time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// TestAddAndRelinkJellyfin covers adding a Jellyfin server, which keeps only its token, then
// signing in to it again, which keeps its ID and name and takes the new token and device.
func TestAddAndRelinkJellyfin(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()

	login := JellyfinLogin{
		Login:  jellyfin.Login{Token: secrets.New("first"), UserID: "user-1", UserName: "nick"},
		Server: jellyfin.Server{Name: "den", Version: "10.11.0"}, URL: "https://jf.example", DeviceID: "dev-1",
	}

	added, err := AddJellyfin(ctx, db, creds, "Jellyfin", &login)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindJellyfin, added.Kind)
	assert.Equal(t, "dev-1", added.Extra[ExtraJellyfinDevice])
	assert.Equal(t, []string{FieldJellyfinToken}, added.Fields)

	_, err = AddJellyfin(ctx, db, creds, "Jellyfin", &login)
	require.ErrorIs(t, err, accounts.ErrExists)

	login.Login.Token, login.DeviceID = secrets.New("second"), "dev-2"

	relinked, err := RelinkJellyfin(ctx, db, creds, &added, &login)
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.Equal(t, "dev-2", relinked.Extra[ExtraJellyfinDevice])

	token, err := creds.Get(ctx, secrets.Item(added.ID, FieldJellyfinToken))
	require.NoError(t, err)
	assert.Equal(t, "second", token.Reveal())

	gone := added
	gone.ID = 99

	_, err = RelinkJellyfin(ctx, db, creds, &gone, &login)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestNewDeviceID covers device IDs naming gofi and differing each time.
func TestNewDeviceID(t *testing.T) {
	t.Parallel()

	first, err := NewDeviceID()
	require.NoError(t, err)

	second, err := NewDeviceID()
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(first, "gofi-"))
	assert.NotEqual(t, first, second)
}

// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestNew covers accepted server URLs and the ones refused.
func TestNew(t *testing.T) {
	t.Parallel()

	client, err := New("https://user:pw@jf.example/sub/?x=1", jellyfintest.ServerDevice, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://jf.example/sub", client.base.String())

	for _, bad := range []string{"jf.example", "ftp://jf.example", "https://", "::"} {
		_, err = New(bad, jellyfintest.ServerDevice, secrets.Secret{}, httpx.NewClient())
		require.ErrorIs(t, err, ErrBadURL, bad)
	}
}

// TestAuthorization covers the header naming gofi, the build's version and the device, with the
// token only after login.
func TestAuthorization(t *testing.T) {
	t.Parallel()

	client, err := New("https://jf.example", jellyfintest.ServerDevice, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t,
		`MediaBrowser Client="gofi", Device="gofi", DeviceId="device-1", Version="`+build.Version()+`"`,
		client.authorization())

	client.token = secrets.New(jellyfintest.ServerToken)
	assert.True(t, strings.HasSuffix(client.authorization(), `, Token="tok-abc123"`))
}

// TestStatusErrors covers the statuses gofi tells apart and a body that is not JSON. It also
// covers a dead server, whose error leaves the token out.
func TestStatusErrors(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info":
			_, _ = w.Write([]byte("<html>"))
		case "/Items":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	ctx := t.Context()

	_, err := newClient(t, server, "wrong").Info(ctx)
	require.ErrorIs(t, err, ErrBadCredentials)

	client := newClient(t, server, jellyfintest.ServerToken)

	_, err = client.Info(ctx)
	require.ErrorIs(t, err, ErrBadResponse)

	_, _, err = client.Albums(ctx, jellyfintest.CatalogUserID, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: catalog.SortAdded})
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.Stream(ctx, jellyfintest.CatalogUserID, "s1", StreamContainers)
	require.ErrorIs(t, err, ErrBadResponse)

	server.Close()

	_, err = client.Info(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), jellyfintest.ServerToken)
}

// TestRedirectsKeepTheCredentials covers a server that redirects every request to another
// server, query and body included. The redirect goes over plain http or from https to plain
// http. A call with the token, a login with the password and a Quick Connect check with its
// secret each fail with httpx.ErrUnsafeRedirect. The other server hears nothing, and no error
// holds a credential.
func TestRedirectsKeepTheCredentials(t *testing.T) {
	t.Parallel()

	const (
		// password is the login's password.
		password = "correct horse"
		// qcSecret is the Quick Connect secret.
		qcSecret = "qc-secret-42"
	)

	for _, start := range []func(*testing.T, string, int) *httptest.Server{
		httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
	} {
		rec := httpxtest.NewRecorder(t)
		origin := start(t, rec.URL(), http.StatusTemporaryRedirect)

		signedIn, err := New(origin.URL, jellyfintest.ServerDevice, secrets.New(jellyfintest.ServerToken), origin.Client())
		require.NoError(t, err)

		_, err = signedIn.Info(t.Context())
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)
		assert.NotContains(t, err.Error(), jellyfintest.ServerToken)

		fresh, err := New(origin.URL, jellyfintest.ServerDevice, secrets.Secret{}, origin.Client())
		require.NoError(t, err)

		_, err = fresh.Login(t.Context(), "nick", secrets.New(password))
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)
		assert.NotContains(t, err.Error(), password)

		_, err = fresh.CheckQuickConnect(t.Context(), &QuickConnectCode{Secret: secrets.New(qcSecret), Code: "123456"})
		require.ErrorIs(t, err, httpx.ErrUnsafeRedirect)
		assert.NotContains(t, err.Error(), qcSecret)

		assert.Empty(t, rec.Requests(), "the other server hears nothing")

		// The same redirect without the guard carries the token over, so the test can fail.
		leaks := httpxtest.NewRecorder(t)
		leaky := start(t, leaks.URL(), http.StatusTemporaryRedirect)

		unguarded, err := New(leaky.URL, jellyfintest.ServerDevice, secrets.New(jellyfintest.ServerToken), leaky.Client())
		require.NoError(t, err)

		unguarded.http = leaky.Client()
		_, _ = unguarded.Info(t.Context())
		assert.True(t, leaks.Carried(jellyfintest.ServerToken))
	}
}

// TestErrorsSignIn covers which of the server's failures a new sign-in fixes: refused
// credentials, but not a missing item or a response that is not the server's.
func TestErrorsSignIn(t *testing.T) {
	t.Parallel()

	for err, signIn := range map[error]bool{ErrBadCredentials: true, ErrNotFound: false, ErrBadResponse: false} {
		assert.Equal(t, signIn, errors.Is(fmt.Errorf("info: %w", err), source.ErrSignIn), "%v", err)
	}
}

// TestClientErrorCategories covers refused credentials asking for a new sign-in and reading as
// refused.
func TestClientErrorCategories(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, ErrBadCredentials, source.ErrSignIn)
	require.ErrorIs(t, ErrBadCredentials, signin.ErrRefused)
}

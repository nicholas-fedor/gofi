// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// TestNew covers accepted server URLs and the ones refused.
func TestNew(t *testing.T) {
	t.Parallel()

	client, err := New("https://user:pw@jf.example/sub/?x=1", testDevice, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://jf.example/sub", client.base.String())

	for _, bad := range []string{"jf.example", "ftp://jf.example", "https://", "::"} {
		_, err = New(bad, testDevice, secrets.Secret{}, httpx.NewClient())
		require.ErrorIs(t, err, ErrBadURL, bad)
	}
}

// TestAuthorization covers the header naming gofi and the device, with the token only after
// login.
func TestAuthorization(t *testing.T) {
	t.Parallel()

	client, err := New("https://jf.example", testDevice, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, `MediaBrowser Client="gofi", Device="gofi", DeviceId="device-1", Version="0.1.0"`,
		client.authorization())

	client.token = secrets.New(testToken)
	assert.True(t, strings.HasSuffix(client.authorization(), `, Token="tok-abc123"`))
}

// TestStatusErrors covers the statuses gofi tells apart, a body that is not JSON, and a dead
// server whose error leaves the token out.
func TestStatusErrors(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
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

	client := newClient(t, server, testToken)

	_, err = client.Info(ctx)
	require.ErrorIs(t, err, ErrBadResponse)

	_, _, err = client.Albums(ctx, testUserID, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10, Sort: sources.SortAdded})
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.Stream(ctx, testUserID, "s1")
	require.ErrorIs(t, err, ErrBadResponse)

	server.Close()

	_, err = client.Info(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
}
